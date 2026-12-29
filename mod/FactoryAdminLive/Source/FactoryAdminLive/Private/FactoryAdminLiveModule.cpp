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
#include "Misc/CommandLine.h"
#include "Misc/CoreDelegates.h"
#include "Misc/FileHelper.h"
#include "Misc/Parse.h"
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
	FTSTicker::GetCoreTicker().RemoveTicker(Again);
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
	if (!FFileHelper::LoadFileToString(Text, *File) || !FJsonSerializer::Deserialize(TJsonReaderFactory<>::Create(Text), Settings) || !Settings.IsValid()
		|| !Settings->TryGetNumberField(TEXT("port"), Port) || !Settings->TryGetStringField(TEXT("token"), Token) || Port < 1024 || Port > 65535 || Token.Len() < 32)
	{
		UE_LOG(LogFactoryAdminLive, Display, TEXT("%s has no port and token, nothing is listening"), *File);
		return;
	}
	if (!TryListen())
	{
		// The port can stay taken for a minute after the last run of the game.
		Again = FTSTicker::GetCoreTicker().AddTicker(FTickerDelegate::CreateLambda([this](float)
		{
			return !TryListen() && Tries < 60;
		}), 5.f);
	}
}

/** The game lets HTTP listeners take all addresses. This one takes only the address of this machine, when it can. */
bool FFactoryAdminLiveModule::TryListen()
{
	// With -multihome=:: sockets are of IPv6 and do not take 127.0.0.1. Then it is all addresses: FactoryAdmin closes
	// the port in the firewall, and Handle refuses everybody who is not on this machine or does not know the secret.
	FString Home;
	const bool bAll = Tries >= 3 || (FParse::Value(FCommandLine::Get(), TEXT("MULTIHOME="), Home) && Home.Contains(TEXT(":")));
	++Tries;

	const FString Mine = FString::Printf(TEXT("(Port=%d,"), Port);
	TArray<FString> Overrides;
	GConfig->GetArray(TEXT("HTTPServer.Listeners"), TEXT("ListenerOverrides"), Overrides, GEngineIni);
	Overrides.RemoveAll([&Mine](const FString& Line) { return Line.StartsWith(Mine); });
	Overrides.Add(Mine + (bAll ? TEXT("BindAddress=any)") : TEXT("BindAddress=127.0.0.1)")));
	GConfig->SetArray(TEXT("HTTPServer.Listeners"), TEXT("ListenerOverrides"), Overrides, GEngineIni);

	Router = FHttpServerModule::Get().GetHttpRouter(Port, true);
	if (!Router.IsValid())
	{
		UE_LOG(LogFactoryAdminLive, Warning, TEXT("Port %d could not be opened on %s, try %d"), Port, bAll ? TEXT("all addresses") : TEXT("127.0.0.1"), Tries);
		return false;
	}
	Route = Router->BindRoute(FHttpPath(TEXT("/live")), EHttpServerRequestVerbs::VERB_POST, FHttpRequestHandler::CreateRaw(this, &FFactoryAdminLiveModule::Handle));
	FHttpServerModule::Get().StartAllListeners();
	UE_LOG(LogFactoryAdminLive, Display, TEXT("Listening on %s, port %d"), bAll ? TEXT("all addresses, for this machine only") : TEXT("127.0.0.1"), Port);
	return true;
}

/** True for 127.0.0.1 and ::1, also in the form that IPv6 sockets give to addresses of IPv4. */
static bool IsThisMachine(const TSharedPtr<FInternetAddr>& Peer)
{
	if (!Peer.IsValid())
	{
		return false;
	}
	FString Ip = Peer->ToString(false);
	Ip.RemoveFromStart(TEXT("["));
	Ip.RemoveFromEnd(TEXT("]"));
	Ip.RemoveFromStart(TEXT("::ffff:"));
	return Ip == TEXT("127.0.0.1") || Ip == TEXT("::1");
}

/** Runs on the game thread, as the HTTP server of the engine is ticked there. */
bool FFactoryAdminLiveModule::Handle(const FHttpServerRequest& Request, const FHttpResultCallback& OnComplete)
{
	const TArray<FString>* Given = Request.Headers.Find(TEXT("X-FactoryAdmin-Token"));
	const bool bLocal = IsThisMachine(Request.PeerAddress);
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
