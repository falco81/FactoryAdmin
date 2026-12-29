#pragma once

#include "CoreMinimal.h"
#include "Containers/Ticker.h"
#include "HttpResultCallback.h"
#include "HttpRouteHandle.h"
#include "Modules/ModuleManager.h"

class FJsonObject;
class IHttpRouter;
struct FHttpServerRequest;

/** Listens on this machine only and does what FactoryAdmin asks for. */
class FFactoryAdminLiveModule : public FDefaultGameModuleImpl
{
public:
	virtual void StartupModule() override;
	virtual void ShutdownModule() override;

private:
	void Listen();
	bool TryListen();
	bool Handle(const FHttpServerRequest& Request, const FHttpResultCallback& OnComplete);

	FDelegateHandle Started;
	TSharedPtr<IHttpRouter> Router;
	FHttpRouteHandle Route;
	FString Token;
	FTSTicker::FDelegateHandle Again;
	int32 Port = 0;
	int32 Tries = 0;
};
