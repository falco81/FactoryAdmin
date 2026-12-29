#include "FactoryAdminLiveModule.h"

#include "LiveActions.h"

#include "Dom/JsonObject.h"
#include "HttpPath.h"
#include "HttpServerModule.h"
#include "HttpServerRequest.h"
#include "HttpServerResponse.h"
#include "IHttpRouter.h"
#include "IPAddress.h"
#include "Misc/ConfigCacheIni.h"
#include "Misc/CoreDelegates.h"
#include "Misc/FileHelper.h"
#include "Misc/Paths.h"
#include "Serialization/JsonReader.h"
#include "Serialization/JsonSerializer.h"

DEFINE_LOG_CATEGORY_STATIC(LogFactoryAdminLive, Log, All);

IMPLEMENT_GAME_MODULE(FFactoryAdminLiveModule, FactoryAdminLive);

namespace
{
	/** Compares everything even after a difference, so that the time tells nothing. */
	bool SameSecret(const FString& A, const FString& B)
	{
		const FTCHARToUTF8 X(*A), Y(*B);
		if (X.Length() != Y.Length())
		{
			return false;
		}
		uint8 Difference = 0;
		for (int32 i = 0; i < X.Length(); i++)
		{
			Difference |= static_cast<uint8>(X.Get()[i]) ^ static_cast<uint8>(Y.Get()[i]);
		}
		return Difference == 0;
	}

	FString ToText(const TSharedRef<FJsonObject>& Object)
	{
		FString Text;
		FJsonSerializer::Serialize(Object, TJsonWriterFactory<TCHAR, TCondensedJsonPrintPolicy<TCHAR>>::Create(&Text));
		return Text;
	}

	TUniquePtr<FHttpServerResponse> Answer(const TSharedRef<FJsonObject>& Object, EHttpServerResponseCodes Code = EHttpServerResponseCodes::Ok)
	{
		TUniquePtr<FHttpServerResponse> Response = FHttpServerResponse::Create(ToText(Object), TEXT("application/json"));
		Response->Code = Code;
		return Response;
	}

	TUniquePtr<FHttpServerResponse> Refuse(const TCHAR* Error, EHttpServerResponseCodes Code)
	{
		const TSharedRef<FJsonObject> Object = MakeShared<FJsonObject>();
		Object->SetStringField(TEXT("error"), Error);
		return Answer(Object, Code);
	}
}

void FFactoryAdminLiveModule::StartupModule()
{
	Started = FCoreDelegates::OnPostEngineInit.AddRaw(this, &FFactoryAdminLiveModule::Listen);
}

void FFactoryAdminLiveModule::ShutdownModule()
{
	FCoreDelegates::OnPostEngineInit.Remove(Started);
	if (Router.IsValid() && Route.IsValid())
	{
		Router->UnbindRoute(Route);
	}
}

/** FactoryAdmin writes the port and the secret before the game starts. Without them the mod does nothing. */
void FFactoryAdminLiveModule::Listen()
{
	const FString File = FPaths::ProjectSavedDir() / TEXT("FactoryAdmin/live.json");
	FString Text;
	TSharedPtr<FJsonObject> Settings;
	int32 Port = 0;
	if (!FFileHelper::LoadFileToString(Text, *File) || !FJsonSerializer::Deserialize(TJsonReaderFactory<>::Create(Text), Settings) || !Settings.IsValid()
		|| !Settings->TryGetNumberField(TEXT("port"), Port) || !Settings->TryGetStringField(TEXT("token"), Token) || Port < 1024 || Port > 65535 || Token.Len() < 32)
	{
		UE_LOG(LogFactoryAdminLive, Display, TEXT("%s has no port and token, nothing is listening"), *File);
		return;
	}
	// The game lets HTTP listeners take all addresses. This one belongs to this machine only.
	TArray<FString> Overrides;
	GConfig->GetArray(TEXT("HTTPServer.Listeners"), TEXT("ListenerOverrides"), Overrides, GEngineIni);
	Overrides.Add(FString::Printf(TEXT("(Port=%d,BindAddress=127.0.0.1)"), Port));
	GConfig->SetArray(TEXT("HTTPServer.Listeners"), TEXT("ListenerOverrides"), Overrides, GEngineIni);

	Router = FHttpServerModule::Get().GetHttpRouter(Port, true);
	if (!Router.IsValid())
	{
		UE_LOG(LogFactoryAdminLive, Error, TEXT("Port %d is taken"), Port);
		return;
	}
	Route = Router->BindRoute(FHttpPath(TEXT("/live")), EHttpServerRequestVerbs::VERB_POST, FHttpRequestHandler::CreateRaw(this, &FFactoryAdminLiveModule::Handle));
	FHttpServerModule::Get().StartAllListeners();
	UE_LOG(LogFactoryAdminLive, Display, TEXT("Listening on 127.0.0.1:%d"), Port);
}

/** Runs on the game thread, as the HTTP server of the engine is ticked there. */
bool FFactoryAdminLiveModule::Handle(const FHttpServerRequest& Request, const FHttpResultCallback& OnComplete)
{
	const TArray<FString>* Given = Request.Headers.Find(TEXT("X-FactoryAdmin-Token"));
	const bool bLocal = Request.PeerAddress.IsValid() && (Request.PeerAddress->ToString(false) == TEXT("127.0.0.1") || Request.PeerAddress->ToString(false) == TEXT("::ffff:127.0.0.1"));
	if (!bLocal || !Given || Given->Num() != 1 || !SameSecret((*Given)[0], Token))
	{
		OnComplete(Refuse(TEXT("denied"), EHttpServerResponseCodes::Denied));
		return true;
	}
	const FUTF8ToTCHAR Body(reinterpret_cast<const ANSICHAR*>(Request.Body.GetData()), Request.Body.Num());
	TSharedPtr<FJsonObject> In;
	if (!FJsonSerializer::Deserialize(TJsonReaderFactory<>::Create(FString(Body.Length(), Body.Get())), In) || !In.IsValid())
	{
		OnComplete(Refuse(TEXT("bad_request"), EHttpServerResponseCodes::BadRequest));
		return true;
	}
	const TSharedRef<FJsonObject> Out = MakeShared<FJsonObject>();
	const FString Error = LiveActions::Run(*In, *Out);
	if (!Error.IsEmpty())
	{
		OnComplete(Refuse(*Error, EHttpServerResponseCodes::BadRequest));
		return true;
	}
	OnComplete(Answer(Out));
	return true;
}
