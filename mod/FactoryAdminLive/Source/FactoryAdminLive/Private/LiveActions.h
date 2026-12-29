#pragma once

#include "CoreMinimal.h"

class FJsonObject;

namespace LiveActions
{
	/** Does what the field "action" says. Returns a short code of an error, or nothing. */
	FString Run(const FJsonObject& In, FJsonObject& Out);
}
