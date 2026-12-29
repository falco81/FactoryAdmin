#include "LiveActions.h"

#include "Buildables/FGBuildable.h"
#include "Buildables/FGBuildableFactory.h"
#include "Buildables/FGBuildableManufacturer.h"
#include "Buildables/FGBuildableStorage.h"
#include "Dom/JsonObject.h"
#include "Dom/JsonValue.h"
#include "Components/PrimitiveComponent.h"
#include "Components/SceneComponent.h"
#include "Components/StaticMeshComponent.h"
#include "Creature/FGCreature.h"
#include "Engine/Engine.h"
#include "Engine/StaticMesh.h"
#include "Engine/World.h"
#include "EngineUtils.h"
#include "FGCharacterPlayer.h"
#include "FGCreatureSubsystem.h"
#include "FGDismantleInterface.h"
#include "FGGamePhaseManager.h"
#include "FGGameRulesSubsystem.h"
#include "FGGameState.h"
#include "FGHealthComponent.h"
#include "FGInventoryComponent.h"
#include "FGPlayerState.h"
#include "FGRecipe.h"
#include "FGResourceSinkSubsystem.h"
#include "FGSchematic.h"
#include "FGSchematicManager.h"
#include "FGTimeSubsystem.h"
#include "FGUnlockSubsystem.h"
#include "FGWaterVolume.h"
#include "GameFramework/Pawn.h"
#include "GameFramework/PlayerController.h"
#include "GameFramework/PlayerState.h"
#include "GameFramework/WorldSettings.h"
#include "Misc/Base64.h"
#include "Misc/Crc.h"
#include "Registry/ModContentRegistry.h"
#include "Resources/FGItemDescriptor.h"
#include "UObject/StrongObjectPtr.h"
#include "UObject/StructOnScope.h"
#include "UObject/UObjectIterator.h"
#include "UObject/UnrealType.h"
#if __has_include("WorldPartition/WorldPartitionStreamingSource.h")
#include "WorldPartition/WorldPartitionStreamingSource.h"
#endif
#include "WorldPartition/WorldPartitionSubsystem.h"

namespace
{
	UWorld* GameWorld()
	{
		for (const FWorldContext& Context : GEngine->GetWorldContexts())
		{
			UWorld* World = Context.World();
			if (World && World->IsGameWorld() && World->HasBegunPlay() && World->GetAuthGameMode())
			{
				return World;
			}
		}
		return nullptr;
	}

	FString Text(const FJsonObject& In, const TCHAR* Field)
	{
		FString Value;
		In.TryGetStringField(Field, Value);
		return Value;
	}

	int32 Whole(const FJsonObject& In, const TCHAR* Field, int32 Otherwise)
	{
		int32 Value = Otherwise;
		In.TryGetNumberField(Field, Value);
		return Value;
	}

	/**
	 * The number of the player in this run of the game, with a mark of the name, so that a number used again after a restart
	 * does not mean somebody else. Never the id of the account: the game keeps it in the form of the newer online services,
	 * where GetUniqueId() is valid but its -> gives a null pointer, which brought the whole game down.
	 */
	FString IdOf(const APlayerState* State)
	{
		return State ? FString::Printf(TEXT("%d-%08x"), State->GetPlayerId(), FCrc::StrCrc32(*State->GetPlayerName())) : FString();
	}

	/** Players are named by IdOf, names alone may be the same. */
	AFGCharacterPlayer* PlayerOf(UWorld* World, const FString& Id)
	{
		if (Id.IsEmpty())
		{
			return nullptr;
		}
		for (FConstPlayerControllerIterator It = World->GetPlayerControllerIterator(); It; ++It)
		{
			const APlayerController* Controller = It->Get();
			if (Controller && IdOf(Controller->PlayerState) == Id)
			{
				return Cast<AFGCharacterPlayer>(Controller->GetPawn());
			}
		}
		return nullptr;
	}

	/** Buildings are named like in a saved game, such as Build_ConstructorMk1_C_2147400000. */
	AFGBuildable* BuildingOf(UWorld* World, const FString& Name)
	{
		if (Name.IsEmpty())
		{
			return nullptr;
		}
		for (TActorIterator<AFGBuildable> It(World); It; ++It)
		{
			if (It->GetName() == Name)
			{
				return *It;
			}
		}
		return nullptr;
	}

	TSubclassOf<UFGItemDescriptor> ItemOf(UWorld* World, const FString& Name)
	{
		const UModContentRegistry* Registry = UModContentRegistry::Get(World);
		if (!Registry || Name.IsEmpty())
		{
			return nullptr;
		}
		for (const FGameObjectRegistration& One : Registry->GetLoadedItemDescriptors())
		{
			UClass* Class = Cast<UClass>(One.RegisteredObject);
			if (Class && Class->GetName() == Name)
			{
				return Class;
			}
		}
		return nullptr;
	}

	UFGInventoryComponent* InventoryOf(UWorld* World, const FJsonObject& In)
	{
		if (const AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player"))))
		{
			return Player->GetInventory();
		}
		AFGBuildableStorage* Storage = Cast<AFGBuildableStorage>(BuildingOf(World, Text(In, TEXT("building"))));
		return Storage ? Storage->GetStorageInventory() : nullptr;
	}

	void ListInventory(const UFGInventoryComponent* Inventory, FJsonObject& Out)
	{
		TArray<TSharedPtr<FJsonValue>> Slots;
		for (int32 i = 0; i < Inventory->GetSizeLinear(); i++)
		{
			FInventoryStack Stack;
			if (Inventory->GetStackFromIndex(i, Stack) && Stack.HasItems())
			{
				const TSharedRef<FJsonObject> Slot = MakeShared<FJsonObject>();
				Slot->SetNumberField(TEXT("slot"), i);
				Slot->SetStringField(TEXT("item"), Stack.Item.GetItemClass()->GetName());
				Slot->SetNumberField(TEXT("count"), Stack.NumItems);
				Slots.Add(MakeShared<FJsonValueObject>(Slot));
			}
		}
		Out.SetNumberField(TEXT("size"), Inventory->GetSizeLinear());
		Out.SetArrayField(TEXT("slots"), Slots);
	}

	/** The rules of one player are private in the game, but its own saves and network find them by their names, and so does this. */
	FBoolProperty* RuleOf(APlayerState* State, const TCHAR* Name, void*& Rules)
	{
		const FStructProperty* Struct = State ? FindFProperty<FStructProperty>(State->GetClass(), TEXT("mPlayerRules")) : nullptr;
		if (!Struct)
		{
			return nullptr;
		}
		Rules = Struct->ContainerPtrToValuePtr<void>(State);
		return FindFProperty<FBoolProperty>(Struct->Struct, Name);
	}

	using FAction = FString (*)(UWorld*, const FJsonObject&, FJsonObject&);

	FString State(UWorld* World, const FJsonObject&, FJsonObject& Out)
	{
		TArray<TSharedPtr<FJsonValue>> Players;
		for (FConstPlayerControllerIterator It = World->GetPlayerControllerIterator(); It; ++It)
		{
			const APlayerController* Controller = It->Get();
			if (!Controller || !Controller->PlayerState)
			{
				continue;
			}
			const TSharedRef<FJsonObject> One = MakeShared<FJsonObject>();
			One->SetStringField(TEXT("id"), IdOf(Controller->PlayerState));
			One->SetStringField(TEXT("name"), Controller->PlayerState->GetPlayerName());
			if (const AFGCharacterPlayer* Player = Cast<AFGCharacterPlayer>(Controller->GetPawn()))
			{
				const FVector At = Player->GetActorLocation();
				One->SetNumberField(TEXT("x"), At.X);
				One->SetNumberField(TEXT("y"), At.Y);
				One->SetNumberField(TEXT("z"), At.Z);
				if (const UFGHealthComponent* Health = Player->GetHealthComponent())
				{
					One->SetBoolField(TEXT("dead"), Health->IsDead());
					One->SetNumberField(TEXT("health"), Health->GetCurrentHealth());
					One->SetNumberField(TEXT("most"), Health->GetMaxHealth());
				}
			}
			if (AFGPlayerState* Mine = Cast<AFGPlayerState>(Controller->PlayerState))
			{
				const TSharedRef<FJsonObject> Powers = MakeShared<FJsonObject>();
				const TPair<const TCHAR*, const TCHAR*> Known[] = {{TEXT("god"), TEXT("GodMode")}, {TEXT("free"), TEXT("NoBuildCost")}, {TEXT("fly"), TEXT("FlightMode")}};
				for (const TPair<const TCHAR*, const TCHAR*>& Each : Known)
				{
					void* Rules = nullptr;
					if (const FBoolProperty* Property = RuleOf(Mine, Each.Value, Rules))
					{
						Powers->SetBoolField(Each.Key, Property->GetPropertyValue_InContainer(Rules));
					}
				}
				Powers->SetBoolField(TEXT("calm"), Mine->GetCreatureHostility() == EPlayerHostilityMode::PHM_Passive);
				One->SetObjectField(TEXT("powers"), Powers);
			}
			Players.Add(MakeShared<FJsonValueObject>(One));
		}
		Out.SetNumberField(TEXT("protocol"), 1);
		Out.SetArrayField(TEXT("players"), Players);
		return FString();
	}

	FString Items(UWorld* World, const FJsonObject&, FJsonObject& Out)
	{
		const UModContentRegistry* Registry = UModContentRegistry::Get(World);
		if (!Registry)
		{
			return TEXT("not_ready");
		}
		TArray<TSharedPtr<FJsonValue>> List;
		for (const FGameObjectRegistration& Each : Registry->GetLoadedItemDescriptors())
		{
			UClass* Class = Cast<UClass>(Each.RegisteredObject);
			if (!Class || UFGItemDescriptor::GetForm(Class) != EResourceForm::RF_SOLID)
			{
				continue; // liquids do not fit into an inventory
			}
			const TSharedRef<FJsonObject> One = MakeShared<FJsonObject>();
			One->SetStringField(TEXT("item"), Class->GetName());
			One->SetStringField(TEXT("name"), UFGItemDescriptor::GetItemName(Class).ToString());
			One->SetNumberField(TEXT("stack"), UFGItemDescriptor::GetStackSize(Class));
			List.Add(MakeShared<FJsonValueObject>(One));
		}
		Out.SetArrayField(TEXT("items"), List);
		return FString();
	}

	FString Inventory(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		const UFGInventoryComponent* Where = InventoryOf(World, In);
		if (!Where)
		{
			return TEXT("no_inventory");
		}
		ListInventory(Where, Out);
		return FString();
	}

	FString Give(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		UFGInventoryComponent* Where = InventoryOf(World, In);
		const TSubclassOf<UFGItemDescriptor> Item = ItemOf(World, Text(In, TEXT("item")));
		int32 Count = Whole(In, TEXT("count"), 0);
		if (!Where)
		{
			return TEXT("no_inventory");
		}
		if (!Item || UFGItemDescriptor::GetForm(Item) != EResourceForm::RF_SOLID)
		{
			return TEXT("no_item");
		}
		if (Count < 1 || Count > 100000)
		{
			return TEXT("bad_count");
		}
		const int32 Most = FMath::Max(1, UFGItemDescriptor::GetStackSize(Item));
		int32 Added = 0;
		while (Count > 0)
		{
			const int32 Part = FMath::Min(Count, Most);
			const int32 Done = Where->AddStack(FInventoryStack(Part, Item), true);
			Added += Done;
			Count -= Part;
			if (Done < Part)
			{
				break; // full, the caller is told how many fitted
			}
		}
		Out.SetNumberField(TEXT("added"), Added);
		return FString();
	}

	FString Take(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		UFGInventoryComponent* Where = InventoryOf(World, In);
		if (!Where)
		{
			return TEXT("no_inventory");
		}
		const int32 Slot = Whole(In, TEXT("slot"), -1);
		FInventoryStack Stack;
		if (Slot < 0 || Slot >= Where->GetSizeLinear() || !Where->GetStackFromIndex(Slot, Stack) || !Stack.HasItems())
		{
			return TEXT("empty_slot");
		}
		if (Stack.Item.GetItemClass()->GetName() != Text(In, TEXT("item")))
		{
			return TEXT("changed"); // somebody has moved things in the meantime
		}
		const int32 Count = FMath::Clamp(Whole(In, TEXT("count"), Stack.NumItems), 1, Stack.NumItems);
		Where->RemoveFromIndex(Slot, Count);
		Out.SetNumberField(TEXT("taken"), Count);
		return FString();
	}

	FString Teleport(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player")));
		FVector To;
		if (!Player)
		{
			return TEXT("no_player");
		}
		if (!In.TryGetNumberField(TEXT("x"), To.X) || !In.TryGetNumberField(TEXT("y"), To.Y) || !In.TryGetNumberField(TEXT("z"), To.Z) || To.ContainsNaN() || To.GetAbsMax() > 1000000.0)
		{
			return TEXT("bad_place");
		}
		return Player->TeleportTo(To, Player->GetActorRotation()) ? FString() : FString(TEXT("no_room"));
	}

	FString Heal(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		const AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player")));
		UFGHealthComponent* Health = Player ? Player->GetHealthComponent() : nullptr;
		if (!Health || Health->IsDead())
		{
			return TEXT("no_player");
		}
		Health->Heal(Health->GetMaxHealth());
		return FString();
	}

	/** Takes a building down. What was in it and what it cost goes to a player when one is given and it fits. */
	FString Dismantle(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		AFGBuildable* Building = BuildingOf(World, Text(In, TEXT("building")));
		if (!Building || !Building->Implements<UFGDismantleInterface>())
		{
			return TEXT("no_building");
		}
		if (!IFGDismantleInterface::Execute_CanDismantle(Building))
		{
			return TEXT("not_allowed");
		}
		TArray<FInventoryStack> Refund;
		const FString To = Text(In, TEXT("player"));
		if (!To.IsEmpty())
		{
			const AFGCharacterPlayer* Player = PlayerOf(World, To);
			if (!Player)
			{
				return TEXT("no_player");
			}
			IFGDismantleInterface::Execute_GetDismantleRefund(Building, Refund, false);
			if (!Player->GetInventory()->HasEnoughSpaceForStacks(Refund))
			{
				return TEXT("no_space");
			}
			Player->GetInventory()->AddStacks(Refund);
		}
		IFGDismantleInterface::Execute_Dismantle(Building);
		Out.SetNumberField(TEXT("refunded"), Refund.Num());
		return FString();
	}

	FString Schematics(UWorld* World, const FJsonObject&, FJsonObject& Out)
	{
		const AFGSchematicManager* Manager = AFGSchematicManager::Get(World);
		if (!Manager)
		{
			return TEXT("not_ready");
		}
		TArray<TSubclassOf<UFGSchematic>> All;
		Manager->GetAllSchematics(All);
		TArray<TSharedPtr<FJsonValue>> List;
		for (const TSubclassOf<UFGSchematic>& Each : All)
		{
			if (!Each)
			{
				continue;
			}
			const TSharedRef<FJsonObject> One = MakeShared<FJsonObject>();
			One->SetStringField(TEXT("schematic"), Each->GetName());
			One->SetStringField(TEXT("name"), UFGSchematic::GetSchematicDisplayName(Each).ToString());
			One->SetNumberField(TEXT("type"), static_cast<int32>(UFGSchematic::GetType(Each)));
			One->SetNumberField(TEXT("tier"), UFGSchematic::GetTechTier(Each));
			One->SetBoolField(TEXT("have"), Manager->IsSchematicPurchased(Each));
			List.Add(MakeShared<FJsonValueObject>(One));
		}
		Out.SetArrayField(TEXT("schematics"), List);
		return FString();
	}

	FString Unlock(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		AFGSchematicManager* Manager = AFGSchematicManager::Get(World);
		if (!Manager)
		{
			return TEXT("not_ready");
		}
		const FString Name = Text(In, TEXT("schematic"));
		TArray<TSubclassOf<UFGSchematic>> All;
		Manager->GetAllSchematics(All);
		for (const TSubclassOf<UFGSchematic>& Each : All)
		{
			if (Each && Each->GetName() == Name)
			{
				if (!Manager->IsSchematicPurchased(Each))
				{
					Manager->GiveAccessToSchematic(Each, nullptr);
				}
				return FString();
			}
		}
		return TEXT("no_schematic");
	}

	FString Coupons(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		AFGResourceSinkSubsystem* Sink = AFGResourceSinkSubsystem::Get(World);
		const int32 Count = Whole(In, TEXT("count"), 0);
		if (!Sink)
		{
			return TEXT("not_ready");
		}
		if (Count < 1 || Count > 100000)
		{
			return TEXT("bad_count");
		}
		Sink->AddResourceSinkCoupons(Count, false);
		Out.SetNumberField(TEXT("coupons"), Sink->GetNumCoupons());
		return FString();
	}

	FString Time(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		AFGTimeOfDaySubsystem* Clock = AFGTimeOfDaySubsystem::Get(World);
		double Hours = -1;
		if (!Clock)
		{
			return TEXT("not_ready");
		}
		if (!In.TryGetNumberField(TEXT("hours"), Hours) || !(Hours >= 0 && Hours < 24))
		{
			return TEXT("bad_time");
		}
		Clock->SetDaySeconds(static_cast<float>(Hours * 3600));
		return FString();
	}

	/* ---- everything else that the game can change while it runs ---- */

	bool Flag(const FJsonObject& In, const TCHAR* Field)
	{
		bool bValue = false;
		In.TryGetBoolField(Field, bValue);
		return bValue;
	}

	double Real(const FJsonObject& In, const TCHAR* Field, double Otherwise)
	{
		double Value = Otherwise;
		return In.TryGetNumberField(Field, Value) && FMath::IsFinite(Value) ? Value : Otherwise;
	}

	APlayerController* ControllerOf(UWorld* World, const FString& Id)
	{
		for (FConstPlayerControllerIterator It = World->GetPlayerControllerIterator(); It; ++It)
		{
			APlayerController* Controller = It->Get();
			if (Controller && Controller->PlayerState && (Id.IsEmpty() || IdOf(Controller->PlayerState) == Id))
			{
				return Controller;
			}
		}
		return nullptr;
	}

	/** A class by its path in the game, which is loaded when it is not yet, or an item by its name. */
	UClass* ClassOf(UWorld* World, const FString& Name)
	{
		if (Name.StartsWith(TEXT("/Game/")) || Name.StartsWith(TEXT("/Script/")))
		{
			return LoadObject<UClass>(nullptr, *Name, nullptr, LOAD_NoWarn | LOAD_Quiet);
		}
		if (UClass* Item = ItemOf(World, Name))
		{
			return Item;
		}
		return nullptr;
	}

	/** Puts a value of the request into a parameter of a function. */
	bool Fill(UWorld* World, const FProperty* Property, void* Values, const TSharedPtr<FJsonValue>& Value)
	{
		if (!Value.IsValid())
		{
			return false;
		}
		double Number = 0;
		FString String;
		if (const FBoolProperty* Bool = CastField<FBoolProperty>(Property))
		{
			bool bValue = false;
			if (!Value->TryGetBool(bValue))
			{
				return false;
			}
			Bool->SetPropertyValue_InContainer(Values, bValue);
			return true;
		}
		if (const FEnumProperty* Enum = CastField<FEnumProperty>(Property))
		{
			if (!Value->TryGetNumber(Number))
			{
				return false;
			}
			Enum->GetUnderlyingProperty()->SetIntPropertyValue(Enum->ContainerPtrToValuePtr<void>(Values), static_cast<int64>(Number));
			return true;
		}
		if (const FNumericProperty* Numeric = CastField<FNumericProperty>(Property))
		{
			if (!Value->TryGetNumber(Number))
			{
				return false;
			}
			void* At = Numeric->ContainerPtrToValuePtr<void>(Values);
			if (Numeric->IsFloatingPoint())
			{
				Numeric->SetFloatingPointPropertyValue(At, Number);
			}
			else
			{
				Numeric->SetIntPropertyValue(At, static_cast<int64>(Number));
			}
			return true;
		}
		if (!Value->TryGetString(String))
		{
			return false;
		}
		if (const FStrProperty* Str = CastField<FStrProperty>(Property))
		{
			Str->SetPropertyValue_InContainer(Values, String);
			return true;
		}
		if (const FNameProperty* Name = CastField<FNameProperty>(Property))
		{
			Name->SetPropertyValue_InContainer(Values, FName(*String));
			return true;
		}
		if (const FClassProperty* Class = CastField<FClassProperty>(Property))
		{
			UClass* Found = ClassOf(World, String);
			if (!Found || !Class->MetaClass || !Found->IsChildOf(Class->MetaClass))
			{
				return false;
			}
			Class->SetObjectPropertyValue_InContainer(Values, Found);
			return true;
		}
		if (const FObjectProperty* Object = CastField<FObjectProperty>(Property))
		{
			UObject* Found = nullptr;
			if (Object->PropertyClass->IsChildOf(AFGCharacterPlayer::StaticClass()))
			{
				Found = PlayerOf(World, String);
			}
			else if (String.StartsWith(TEXT("/Game/")))
			{
				Found = LoadObject<UObject>(nullptr, *String, nullptr, LOAD_NoWarn | LOAD_Quiet);
			}
			if (!Found || !Found->IsA(Object->PropertyClass))
			{
				return false;
			}
			Object->SetObjectPropertyValue_InContainer(Values, Found);
			return true;
		}
		return false;
	}

	/** The game may spell its names with other small and capital letters than the source does. */
	TSharedPtr<FJsonValue> Named(const TSharedPtr<FJsonObject>& Values, const FString& Name)
	{
		if (Values.IsValid())
		{
			for (const auto& Each : Values->Values)
			{
				if (FString(*Each.Key).Equals(Name, ESearchCase::IgnoreCase))
				{
					return Each.Value;
				}
			}
		}
		return nullptr;
	}

	/** Calls a function of the game by its name. Functions that are not there or want something else are refused, not guessed. */
	FString Invoke(UWorld* World, UObject* Target, const FString& Name, const TSharedPtr<FJsonObject>& Values, FJsonObject* Out)
	{
		UFunction* Function = Target ? Target->FindFunction(FName(*Name)) : nullptr;
		if (!Function)
		{
			return TEXT("no_function");
		}
		FStructOnScope Params(Function);
		for (TFieldIterator<FProperty> It(Function); It && It->HasAnyPropertyFlags(CPF_Parm); ++It)
		{
			if (!It->HasAnyPropertyFlags(CPF_ReturnParm) && !Fill(World, *It, Params.GetStructMemory(), Named(Values, It->GetName())))
			{
				return TEXT("bad_value");
			}
		}
		Target->ProcessEvent(Function, Params.GetStructMemory());
		if (const FProperty* Result = Out ? Function->GetReturnProperty() : nullptr)
		{
			if (const FBoolProperty* Bool = CastField<FBoolProperty>(Result))
			{
				Out->SetBoolField(TEXT("result"), Bool->GetPropertyValue_InContainer(Params.GetStructMemory()));
			}
			else if (const FNumericProperty* Numeric = CastField<FNumericProperty>(Result))
			{
				const void* At = Numeric->ContainerPtrToValuePtr<void>(Params.GetStructMemory());
				Out->SetNumberField(TEXT("result"), Numeric->IsFloatingPoint() ? Numeric->GetFloatingPointPropertyValue(At) : static_cast<double>(Numeric->GetSignedIntPropertyValue(At)));
			}
		}
		return FString();
	}

	const TCHAR* const CheatClass = TEXT("/Script/FactoryGame.FGCheatManager");

	/** Which of the cheats built into the game this version of it has. */
	FString Cheats(UWorld*, const FJsonObject&, FJsonObject& Out)
	{
		TArray<TSharedPtr<FJsonValue>> List;
		const UClass* Class = FindObject<UClass>(nullptr, CheatClass);
		if (!Class)
		{
			return TEXT("no_function");
		}
		for (TFieldIterator<UFunction> It(Class, EFieldIterationFlags::None); It; ++It)
		{
			List.Add(MakeShared<FJsonValueString>(It->GetName()));
		}
		Out.SetArrayField(TEXT("cheats"), List);
		return FString();
	}

	/** One of the cheats built into the game. They belong to a player, so somebody has to be connected. */
	FString Cheat(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		APlayerController* Controller = ControllerOf(World, Text(In, TEXT("player")));
		UClass* Class = FindObject<UClass>(nullptr, CheatClass);
		if (!Controller)
		{
			return TEXT("nobody");
		}
		if (!Class)
		{
			return TEXT("no_function");
		}
		const TSharedPtr<FJsonObject>* Values = nullptr;
		In.TryGetObjectField(TEXT("values"), Values);
		const TStrongObjectPtr<UObject> Manager(NewObject<UObject>(Controller, Class));
		return Invoke(World, Manager.Get(), Text(In, TEXT("function")), Values ? *Values : nullptr, &Out);
	}

	/** What is switched on for everybody. */
	FString Rules(UWorld* World, const FJsonObject&, FJsonObject& Out)
	{
		const AFGGameState* Game = World->GetGameState<AFGGameState>();
		const AFGGameRulesSubsystem* Subsystem = AFGGameRulesSubsystem::Get(World);
		if (!Game || !Subsystem)
		{
			return TEXT("not_ready");
		}
		const TSharedRef<FJsonObject> On = MakeShared<FJsonObject>();
		On->SetBoolField(TEXT("nopower"), Game->GetCheatNoPower());
		On->SetBoolField(TEXT("nocost"), Game->GetCheatNoCost());
		On->SetBoolField(TEXT("nofuel"), Game->GetCheatNoFuel());
		On->SetBoolField(TEXT("fastcraft"), Game->GetCheatTurboProductionMode());
		On->SetBoolField(TEXT("fastbuild"), Game->GetCheatTurboBuildMode());
		On->SetBoolField(TEXT("nounlock"), Subsystem->GetNoUnlockCost());
		if (const AFGCreatureSubsystem* Creatures = AFGCreatureSubsystem::Get(World))
		{
			On->SetBoolField(TEXT("nospiders"), Creatures->GetArachnidCreaturesDisabled());
			On->SetBoolField(TEXT("fight"), Creatures->CanCreaturesAttackEachother());
		}
		if (const AFGUnlockSubsystem* Unlocks = AFGUnlockSubsystem::Get(World))
		{
			On->SetBoolField(TEXT("map"), Unlocks->GetIsMapUnlocked());
			On->SetBoolField(TEXT("blueprints"), Unlocks->GetIsBlueprintsUnlocked());
			On->SetBoolField(TEXT("customizer"), Unlocks->GetIsCustomizerUnlocked());
			On->SetBoolField(TEXT("efficiency"), Unlocks->GetIsBuildingEfficiencyUnlocked());
			On->SetBoolField(TEXT("overclock"), Unlocks->GetIsBuildingOverclockUnlocked());
			On->SetBoolField(TEXT("boost"), Unlocks->GetIsBuildingProductionBoostUnlocked());
			On->SetBoolField(TEXT("daisy"), Unlocks->IsCircuitDaisyChainingUnlocked());
			Out.SetNumberField(TEXT("slots"), Unlocks->GetNumTotalInventorySlots());
			Out.SetNumberField(TEXT("armslots"), Unlocks->GetNumTotalArmEquipmentSlots());
		}
		if (const AFGGamePhaseManager* Phases = AFGGamePhaseManager::Get(World))
		{
			Out.SetNumberField(TEXT("phase"), Phases->GetGamePhaseIndexFromGamePhase(Phases->GetCurrentGamePhase()));
		}
		if (const AWorldSettings* Settings = World->GetWorldSettings())
		{
			Out.SetNumberField(TEXT("speed"), Settings->TimeDilation);
		}
		if (const AFGResourceSinkSubsystem* Sink = AFGResourceSinkSubsystem::Get(World))
		{
			Out.SetNumberField(TEXT("coupons"), Sink->GetNumCoupons());
		}
		Out.SetObjectField(TEXT("on"), On);
		return FString();
	}

	FString Rule(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		AFGGameState* Game = World->GetGameState<AFGGameState>();
		AFGGameRulesSubsystem* Subsystem = AFGGameRulesSubsystem::Get(World);
		AFGCreatureSubsystem* Creatures = AFGCreatureSubsystem::Get(World);
		AFGUnlockSubsystem* Unlocks = AFGUnlockSubsystem::Get(World);
		AFGGamePhaseManager* Phases = AFGGamePhaseManager::Get(World);
		AFGTimeOfDaySubsystem* Clock = AFGTimeOfDaySubsystem::Get(World);
		if (!Game || !Subsystem || !Creatures || !Unlocks || !Phases || !Clock)
		{
			return TEXT("not_ready");
		}
		const FString Name = Text(In, TEXT("rule"));
		const bool bOn = Flag(In, TEXT("on"));
		const double Value = Real(In, TEXT("value"), 0);
		if (Name == TEXT("nopower")) { Game->SetCheatNoPower(bOn); }
		else if (Name == TEXT("nocost")) { Game->SetCheatNoCost(bOn); }
		else if (Name == TEXT("nofuel")) { Game->SetCheatNoFuel(bOn); }
		else if (Name == TEXT("fastcraft")) { Game->SetCheatTurboProductionMode(bOn); }
		else if (Name == TEXT("fastbuild")) { Game->SetCheatTurboBuildMode(bOn); }
		else if (Name == TEXT("nounlock")) { Subsystem->SetNoUnlockCost(bOn); }
		else if (Name == TEXT("nospiders")) { Subsystem->SetArachnidCreaturesDisabled(bOn); }
		else if (Name == TEXT("fight")) { Creatures->SetCreaturesCanAttackEachother(bOn); }
		else if (Name == TEXT("map")) { Unlocks->UnlockMap(); }
		else if (Name == TEXT("blueprints")) { Unlocks->UnlockBlueprints(); }
		else if (Name == TEXT("customizer")) { Unlocks->UnlockCustomizer(); }
		else if (Name == TEXT("efficiency")) { Unlocks->UnlockBuildEfficiency(); }
		else if (Name == TEXT("overclock")) { Unlocks->UnlockBuildOverclock(); }
		else if (Name == TEXT("boost")) { Unlocks->UnlockBuildProductionBoost(); }
		else if (Name == TEXT("daisy")) { Unlocks->UnlockCircuitDaisyChaining(); }
		else if (Name == TEXT("milestones")) { Subsystem->UnlockAllMileStoneSchematics(); }
		else if (Name == TEXT("shop")) { Subsystem->UnlockAllResourceSinkSchematics(); }
		else if (Name == TEXT("research")) { Subsystem->UnlockAllResearchSchematics(); }
		else if (Name == TEXT("slots") && Value >= 1 && Value <= 200) { Unlocks->UnlockInventorySlots(static_cast<int32>(Value)); }
		else if (Name == TEXT("armslots") && Value >= 1 && Value <= 10) { Unlocks->UnlockArmEquipmentSlots(static_cast<int32>(Value)); }
		else if (Name == TEXT("depotlimit") && Value >= 1 && Value <= 100) { Unlocks->UnlockCentralStorageItemStackLimit(static_cast<int32>(Value)); }
		else if (Name == TEXT("depotslots") && Value >= 1 && Value <= 100) { Unlocks->UnlockCentralStorageUploadSlots(static_cast<int32>(Value)); }
		else if (Name == TEXT("speed") && Value >= 0.1 && Value <= 10) { World->GetWorldSettings()->SetTimeDilation(static_cast<float>(Value)); }
		else if (Name == TEXT("dayspeed") && Value >= 0 && Value <= 1000) { Clock->SetTimeSpeedMultiplier(static_cast<float>(Value)); }
		else if (Name == TEXT("phase") && Value >= 0 && Value <= 20) { return Phases->SetGamePhaseFromGamePhaseIndex(static_cast<int32>(Value)) ? FString() : FString(TEXT("bad_value")); }
		else { return TEXT("bad_value"); }
		return FString();
	}

	/** Switches something on or off for one player: god, free, fly or calm. */
	FString Power(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		APlayerController* Controller = ControllerOf(World, Text(In, TEXT("player")));
		AFGPlayerState* State = Controller ? Cast<AFGPlayerState>(Controller->PlayerState) : nullptr;
		if (!State || Text(In, TEXT("player")).IsEmpty())
		{
			return TEXT("no_player");
		}
		const FString Name = Text(In, TEXT("power"));
		const bool bOn = Flag(In, TEXT("on"));
		if (Name == TEXT("calm"))
		{
			State->SetCreatureHostility(bOn ? EPlayerHostilityMode::PHM_Passive : EPlayerHostilityMode::PHM_Default);
			return FString();
		}
		const TCHAR* Field = Name == TEXT("god") ? TEXT("GodMode") : Name == TEXT("free") ? TEXT("NoBuildCost") : Name == TEXT("fly") ? TEXT("FlightMode") : nullptr;
		if (!Field)
		{
			return TEXT("bad_value");
		}
		void* Rules = nullptr;
		const FBoolProperty* Property = RuleOf(State, Field, Rules);
		UFunction* Function = State->FindFunction(FName(*(FString(TEXT("Server_Set")) + Field)));
		if (!Property || !Function)
		{
			return TEXT("no_function");
		}
		const FBoolProperty* Value = CastField<FBoolProperty>(Function->PropertyLink);
		if (!Value)
		{
			return TEXT("no_function");
		}
		FStructOnScope Params(Function);
		Value->SetPropertyValue_InContainer(Params.GetStructMemory(), bOn);
		State->ProcessEvent(Function, Params.GetStructMemory());
		if (Property->GetPropertyValue_InContainer(Rules) != bOn)
		{
			Property->SetPropertyValue_InContainer(Rules, bOn);
		}
		State->ForceNetUpdate();
		return FString();
	}

	FString Life(UWorld* World, const FJsonObject& In, FJsonObject&)
	{
		AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player")));
		UFGHealthComponent* Health = Player ? Player->GetHealthComponent() : nullptr;
		if (!Health)
		{
			return TEXT("no_player");
		}
		const FString What = Text(In, TEXT("what"));
		if (What == TEXT("revive"))
		{
			if (Health->IsDead())
			{
				Player->RevivePlayerWithFullHealth();
			}
			return FString();
		}
		if (Health->IsDead())
		{
			return TEXT("no_player");
		}
		if (What == TEXT("kill"))
		{
			Health->Kill();
		}
		else if (What == TEXT("trip"))
		{
			Player->RagdollCharacter(true);
		}
		else if (What == TEXT("empty") && Player->GetInventory())
		{
			Player->GetInventory()->Empty();
		}
		else if (What == TEXT("most"))
		{
			const double Value = Real(In, TEXT("value"), 0);
			if (!(Value >= 1 && Value <= 100000))
			{
				return TEXT("bad_value");
			}
			Health->SetMaxHealth(static_cast<float>(Value));
			Health->Heal(static_cast<float>(Value));
		}
		else
		{
			return TEXT("bad_value");
		}
		return FString();
	}

	/** Puts creatures or vehicles around a player. */
	FString Spawn(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		const AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player")));
		if (!Player)
		{
			return TEXT("no_player");
		}
		UClass* Class = ClassOf(World, Text(In, TEXT("class")));
		const UClass* Vehicle = FindObject<UClass>(nullptr, TEXT("/Script/FactoryGame.FGVehicle"));
		if (!Class || !(Class->IsChildOf(AFGCreature::StaticClass()) || (Vehicle && Class->IsChildOf(Vehicle))) || Class->HasAnyClassFlags(CLASS_Abstract))
		{
			return TEXT("bad_value");
		}
		const int32 Count = FMath::Clamp(Whole(In, TEXT("count"), 1), 1, 50);
		FActorSpawnParameters How;
		How.SpawnCollisionHandlingOverride = ESpawnActorCollisionHandlingMethod::AdjustIfPossibleButDontSpawnIfColliding;
		int32 Done = 0;
		for (int32 Index = 0; Index < Count; ++Index)
		{
			const double Angle = 2 * UE_PI * Index / Count, Away = 1000 + 100 * Count;
			const FVector At = Player->GetActorLocation() + FVector(FMath::Cos(Angle) * Away, FMath::Sin(Angle) * Away, 400);
			if (APawn* Pawn = World->SpawnActor<APawn>(Class, At, FRotator(0, FMath::RadiansToDegrees(Angle), 0), How))
			{
				if (!Vehicle || !Class->IsChildOf(Vehicle))
				{
					Pawn->SpawnDefaultController();
				}
				++Done;
			}
		}
		Out.SetNumberField(TEXT("added"), Done);
		return Done ? FString() : FString(TEXT("no_room"));
	}

	/** Kills creatures around a player, or all that are loaded. */
	FString Hunt(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		const AFGCharacterPlayer* Player = PlayerOf(World, Text(In, TEXT("player")));
		const double Radius = Real(In, TEXT("value"), 0) * 100;
		if (Radius > 0 && !Player)
		{
			return TEXT("no_player");
		}
		TArray<UFGHealthComponent*> Found;
		for (TActorIterator<AFGCreature> It(World); It; ++It)
		{
			UFGHealthComponent* Health = It->FindComponentByClass<UFGHealthComponent>();
			if (Health && !Health->IsDead() && (Radius <= 0 || FVector::Dist(It->GetActorLocation(), Player->GetActorLocation()) <= Radius))
			{
				Found.Add(Health);
			}
		}
		for (UFGHealthComponent* Health : Found)
		{
			Health->Kill();
		}
		Out.SetNumberField(TEXT("taken"), Found.Num());
		return FString();
	}

	/** What a machine makes and how fast, with "set" also a change of it. */
	FString Machine(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		AFGBuildableFactory* Factory = Cast<AFGBuildableFactory>(BuildingOf(World, Text(In, TEXT("building"))));
		if (!Factory)
		{
			return TEXT("no_building");
		}
		AFGBuildableManufacturer* Maker = Cast<AFGBuildableManufacturer>(Factory);
		TArray<TSubclassOf<UFGRecipe>> Recipes;
		if (Maker)
		{
			Maker->GetAvailableRecipes(Recipes);
		}
		if (Flag(In, TEXT("set")))
		{
			const FString Name = Text(In, TEXT("recipe"));
			if (!Name.IsEmpty())
			{
				const TSubclassOf<UFGRecipe>* Recipe = Recipes.FindByPredicate([&Name](const TSubclassOf<UFGRecipe>& Each) { return Each && Each->GetName() == Name; });
				if (!Recipe)
				{
					return TEXT("bad_value");
				}
				if (Maker->GetCurrentRecipe() != *Recipe)
				{
					Maker->SetRecipe(*Recipe);
				}
			}
			const double Speed = Real(In, TEXT("speed"), -1);
			if (Speed >= 0.01 && Speed <= 10)
			{
				Factory->SetPendingPotential(static_cast<float>(Speed));
			}
			bool bPaused = false;
			if (In.TryGetBoolField(TEXT("paused"), bPaused))
			{
				Factory->SetIsProductionPaused(bPaused);
			}
		}
		TArray<TSharedPtr<FJsonValue>> List;
		for (const TSubclassOf<UFGRecipe>& Each : Recipes)
		{
			if (Each)
			{
				const TSharedRef<FJsonObject> One = MakeShared<FJsonObject>();
				One->SetStringField(TEXT("recipe"), Each->GetName());
				One->SetStringField(TEXT("name"), UFGRecipe::GetRecipeName(Each).ToString());
				List.Add(MakeShared<FJsonValueObject>(One));
			}
		}
		Out.SetArrayField(TEXT("recipes"), List);
		Out.SetStringField(TEXT("recipe"), Maker && Maker->GetCurrentRecipe() ? Maker->GetCurrentRecipe()->GetName() : FString());
		Out.SetNumberField(TEXT("speed"), Factory->GetPendingPotential());
		Out.SetNumberField(TEXT("most"), Factory->GetCurrentMaxPotential());
		Out.SetBoolField(TEXT("paused"), Factory->IsProductionPaused());
		return FString();
	}

	/** Loads the land around one place, as a player there would. The class is found by its name, the game may not have it. */
	TWeakObjectPtr<AActor> Scout;
	uint64 ScoutMoved = 0;

	double ScoutReach = 0; // 0 is what a player at the place would have loaded
	bool bNoReach = false; // this engine cannot be told a distance

	/** Loads everything up to a distance instead of what a player at the place would have loaded. */
	bool SetReach(UActorComponent* Component, double Reach)
	{
		const FArrayProperty* Shapes = FindFProperty<FArrayProperty>(Component->GetClass(), TEXT("Shapes"));
		const FStructProperty* Shape = Shapes ? CastField<FStructProperty>(Shapes->Inner) : nullptr;
		const FBoolProperty* Grid = Shape ? FindFProperty<FBoolProperty>(Shape->Struct, TEXT("bUseGridLoadingRange")) : nullptr;
		const FNumericProperty* Radius = Shape ? FindFProperty<FNumericProperty>(Shape->Struct, TEXT("Radius")) : nullptr;
		if (!Grid || !Radius || !Radius->IsFloatingPoint())
		{
			return false;
		}
		FScriptArrayHelper_InContainer List(Shapes, Component);
		List.Resize(1);
		Grid->SetPropertyValue_InContainer(List.GetRawPtr(0), false);
		Radius->SetFloatingPointPropertyValue(Radius->ContainerPtrToValuePtr<void>(List.GetRawPtr(0)), Reach);
		return true;
	}

	bool SendScout(UWorld* World, const FVector& Place, double Reach)
	{
		if (Reach > 0 && bNoReach)
		{
			return false;
		}
		if (Scout.IsValid() && ScoutReach != Reach)
		{
			Scout->Destroy();
			Scout.Reset();
		}
		if (!Scout.IsValid() || Scout->GetWorld() != World)
		{
			UClass* Class = FindObject<UClass>(nullptr, TEXT("/Script/Engine.WorldPartitionStreamingSourceComponent"));
			AActor* Actor = Class ? World->SpawnActor<AActor>() : nullptr;
			if (!Actor)
			{
				return false;
			}
			USceneComponent* Root = NewObject<USceneComponent>(Actor);
			Actor->SetRootComponent(Root);
			Root->RegisterComponent();
			Actor->SetActorLocation(Place);
			UActorComponent* Component = NewObject<UActorComponent>(Actor, Class);
			if (Reach > 0 && !SetReach(Component, Reach))
			{
				bNoReach = true;
				Actor->Destroy();
				return false;
			}
			Component->RegisterComponent();
			Scout = Actor;
			ScoutReach = Reach;
			ScoutMoved = GFrameCounter;
		}
		else if (!Scout->GetActorLocation().Equals(Place, 1))
		{
			Scout->SetActorLocation(Place);
			ScoutMoved = GFrameCounter;
		}
		return true;
	}

	bool ScoutReady()
	{
		if (!Scout.IsValid() || GFrameCounter < ScoutMoved + 10)
		{
			return false;
		}
		if (ScoutReach > 0)
		{
			UWorldPartitionSubsystem* Partition = Scout->GetWorld()->GetSubsystem<UWorldPartitionSubsystem>();
			FWorldPartitionStreamingQuerySource Around;
			Around.bSpatialQuery = true;
			Around.Location = Scout->GetActorLocation();
			Around.bUseGridLoadingRange = false;
			Around.Radius = ScoutReach;
			TArray<FWorldPartitionStreamingQuerySource> Places;
			Places.Add(Around);
			// Headers of the engine only announce the states, so the value is looked up by its name.
			const UEnum* States = FindObject<UEnum>(nullptr, TEXT("/Script/Engine.EWorldPartitionRuntimeCellState"));
			const int64 Activated = States ? States->GetValueByNameString(TEXT("Activated")) : INDEX_NONE;
			return Partition && Activated != INDEX_NONE && Partition->IsStreamingCompleted(static_cast<EWorldPartitionRuntimeCellState>(Activated), Places, false);
		}
		for (UActorComponent* Component : Scout->GetComponents())
		{
			UFunction* Function = Component ? Component->FindFunction(TEXT("IsStreamingCompleted")) : nullptr;
			const FBoolProperty* Result = Function ? CastField<FBoolProperty>(Function->GetReturnProperty()) : nullptr;
			if (Result && Function->ParmsSize <= 64)
			{
				uint8 Values[64] = {};
				Component->ProcessEvent(Function, Values);
				return Result->GetPropertyValue_InContainer(Values);
			}
		}
		return false;
	}

	/** The land, not what is built or grows on it. */
	bool IsLand(const FHitResult& Hit)
	{
		const AActor* Actor = Hit.GetActor();
		const UPrimitiveComponent* Component = Hit.GetComponent();
		if (!Actor || !Component || Component->GetCollisionResponseToChannel(ECC_Visibility) != ECR_Block || Actor->IsA<AFGBuildable>() || Actor->IsA<APawn>())
		{
			return false;
		}
		const FString Class = Actor->GetClass()->GetName();
		return !Class.Contains(TEXT("AbstractInstance")) && !Class.Contains(TEXT("Foliage")) && !Class.StartsWith(TEXT("Build_"));
	}

	FString Samples(const TArray<int16>& Values)
	{
		return FBase64::Encode(reinterpret_cast<const uint8*>(Values.GetData()), Values.Num() * sizeof(int16));
	}

	/** Water that is only a picture: a flat mesh without a volume, as on the edges of the world. */
	struct FSheet
	{
		TWeakObjectPtr<UStaticMeshComponent> Component;
		FBox Box; // of the mesh itself
		FBox Around; // in the world
	};
	TArray<FSheet> Sheets;
	uint64 SheetsFrom = 0;
	TWeakObjectPtr<UWorld> SheetsOf;

	bool IsWaterName(const FString& Name)
	{
		const bool bWater = Name.Contains(TEXT("Water")) || Name.Contains(TEXT("Ocean")) || Name.Contains(TEXT("River")) || Name.Contains(TEXT("Lake"));
		return bWater && !Name.Contains(TEXT("fall")) && !Name.Contains(TEXT("Pump")) && !Name.Contains(TEXT("Build"));
	}

	/** Going through everything that is loaded takes a while, so the list is kept until other land is loaded. */
	void FindSheets(UWorld* World)
	{
		if (SheetsOf == World && SheetsFrom >= ScoutMoved && GFrameCounter < SheetsFrom + 300)
		{
			return;
		}
		SheetsOf = World;
		SheetsFrom = GFrameCounter;
		Sheets.Reset();
		for (TObjectIterator<UStaticMeshComponent> It; It; ++It)
		{
			const UStaticMesh* Mesh = nullptr;
			if (It->GetWorld() == World && It->IsRegistered())
			{
				Mesh = It->GetStaticMesh();
			}
			if (!Mesh || !It->GetOwner() || It->GetOwner()->IsA<AFGBuildable>() || !(IsWaterName(Mesh->GetName()) || IsWaterName(It->GetOwner()->GetClass()->GetName())))
			{
				continue;
			}
			const FBox Around = It->Bounds.GetBox();
			const FVector Size = Around.GetSize();
			if (Size.Z < 500 && Size.X > 400 && Size.Y > 400)
			{
				Sheets.Add({*It, Mesh->GetBoundingBox(), Around});
			}
		}
	}

	/** The surface of a volume at a place. Its box can reach higher than the water, so the first wet depth is looked for. */
	double SurfaceOf(AFGWaterVolume* Water, const FBox& Box, const FVector2D& At)
	{
		const auto Wet = [Water, &At](double Z) { return Water->EncompassesPoint(FVector(At, Z)); };
		if (Wet(Box.Max.Z - 10))
		{
			return Box.Max.Z;
		}
		double Dry = Box.Max.Z - 10;
		for (double Depth = 50; Depth < Box.GetSize().Z; Depth *= 2)
		{
			double Z = Box.Max.Z - Depth;
			if (Wet(Z))
			{
				while (Dry - Z > 10)
				{
					const double Middle = (Dry + Z) / 2;
					(Wet(Middle) ? Z : Dry) = Middle;
				}
				return Z;
			}
			Dry = Z;
		}
		return -1e6;
	}

	/** Everything that the game has at one place, to find out why the map shows something else. */
	FString Place(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		const FVector2D At(Real(In, TEXT("x"), 0), Real(In, TEXT("y"), 0));
		TArray<TSharedPtr<FJsonValue>> Lines;
		const auto Say = [&Lines](const FString& Line) { if (Lines.Num() < 80) { Lines.Add(MakeShared<FJsonValueString>(Line)); } };
		FCollisionQueryParams Params(FName(TEXT("FactoryAdminPlace")), false);
		for (int32 Try = 0; Try < 12; ++Try)
		{
			FHitResult Hit;
			if (!World->LineTraceSingleByObjectType(Hit, FVector(At, 250000), FVector(At, -250000), FCollisionObjectQueryParams(ECC_WorldStatic), Params) || !Hit.GetComponent())
			{
				break;
			}
			Say(FString::Printf(TEXT("hit %.0f %s %s %s"), Hit.ImpactPoint.Z, *GetNameSafe(Hit.GetActor()), *Hit.GetComponent()->GetName(), IsLand(Hit) ? TEXT("land") : TEXT("no land")));
			Params.AddIgnoredComponent(Hit.GetComponent());
		}
		for (TActorIterator<AFGWaterVolume> It(World); It; ++It)
		{
			const FBox Box = It->GetComponentsBoundingBox(true);
			if (Box.IsValid && Box.IsInsideXY(FVector(At, 0)))
			{
				Say(FString::Printf(TEXT("volume %s %.0f to %.0f, surface %.0f"), *It->GetName(), Box.Min.Z, Box.Max.Z, SurfaceOf(*It, Box, At)));
			}
		}
		for (TObjectIterator<UPrimitiveComponent> It; It; ++It)
		{
			if (It->GetWorld() != World || !It->IsRegistered() || !It->GetOwner() || !It->Bounds.GetBox().IsInsideXY(FVector(At, 0)))
			{
				continue;
			}
			const UStaticMeshComponent* Component = Cast<UStaticMeshComponent>(*It);
			const UStaticMesh* Shape = nullptr;
			if (Component)
			{
				Shape = Component->GetStaticMesh();
			}
			const FString Mesh = GetNameSafe(Shape), Class = It->GetOwner()->GetClass()->GetName();
			if (IsWaterName(Mesh) || IsWaterName(Class) || IsWaterName(It->GetName()))
			{
				const FBox Box = It->Bounds.GetBox();
				Say(FString::Printf(TEXT("water %s %s %s %.0f to %.0f"), *Class, *It->GetClass()->GetName(), *Mesh, Box.Min.Z, Box.Max.Z));
			}
		}
		Out.SetArrayField(TEXT("lines"), Lines);
		return FString();
	}

	/** Heights of a square of land and of the water above it, in tenths of a metre. -32768 is not known. */
	FString Terrain(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		bool bStop = false, bLoad = false, bNow = false, bWhole = false;
		In.TryGetBoolField(TEXT("stop"), bStop);
		In.TryGetBoolField(TEXT("load"), bLoad);
		In.TryGetBoolField(TEXT("now"), bNow);
		if (bStop)
		{
			if (Scout.IsValid())
			{
				Scout->Destroy();
			}
			return FString();
		}
		double X = 0, Y = 0;
		const int32 Size = Whole(In, TEXT("size"), 0), Step = Whole(In, TEXT("step"), 0);
		if (!In.TryGetNumberField(TEXT("x"), X) || !In.TryGetNumberField(TEXT("y"), Y) || Size < 1 || Size > 64 || Step < 50 || Step > 10000 || !(FMath::Abs(X) < 1e6) || !(FMath::Abs(Y) < 1e6))
		{
			return TEXT("bad_request");
		}
		if (bLoad)
		{
			// With a middle and a radius the land of many squares is loaded at once and stays for all of them.
			double MiddleX = 0, MiddleY = 0;
			const int32 Radius = Whole(In, TEXT("radius"), 0);
			const bool bArea = Radius >= 5000 && Radius <= 100000 && In.TryGetNumberField(TEXT("cx"), MiddleX) && In.TryGetNumberField(TEXT("cy"), MiddleY)
				&& FMath::Abs(MiddleX) < 1e6 && FMath::Abs(MiddleY) < 1e6 && SendScout(World, FVector(MiddleX, MiddleY, 10000), Radius);
			if (!bArea)
			{
				SendScout(World, FVector(X + Size * Step / 2, Y + Size * Step / 2, 10000), 0);
			}
			const bool bComplete = ScoutReady();
			bWhole = bComplete;
			Out.SetBoolField(TEXT("area"), bArea);
			Out.SetBoolField(TEXT("complete"), bComplete);
			if (!bNow && !bComplete)
			{
				Out.SetBoolField(TEXT("ready"), false);
				return FString();
			}
		}
		const FBox Square(FVector(X, Y, -1e6), FVector(X + Size * Step, Y + Size * Step, 1e6));
		TArray<TPair<AFGWaterVolume*, FBox>> Waters;
		for (TActorIterator<AFGWaterVolume> It(World); It; ++It)
		{
			const FBox Box = It->GetComponentsBoundingBox(true);
			if (Box.IsValid && Box.Intersect(Square))
			{
				Waters.Emplace(*It, Box);
			}
		}
		FindSheets(World);
		TArray<const FSheet*> Near;
		for (const FSheet& Sheet : Sheets)
		{
			if (Sheet.Component.IsValid() && Sheet.Around.Intersect(Square))
			{
				Near.Add(&Sheet);
			}
		}
		TArray<int16> Heights, Levels;
		Heights.Init(MIN_int16, Size * Size);
		Levels.Init(MIN_int16, Size * Size);
		FCollisionQueryParams Params(FName(TEXT("FactoryAdminTerrain")), false);
		for (int32 Index = 0; Index < Size * Size; ++Index)
		{
			const FVector2D At(X + Index % Size * Step, Y + Index / Size * Step);
			double Ground = -1e6;
			for (int32 Try = 0; Try < 24; ++Try) // what is in the way is passed over, also for the next samples
			{
				FHitResult Hit;
				if (!World->LineTraceSingleByObjectType(Hit, FVector(At, 250000), FVector(At, -100000), FCollisionObjectQueryParams(ECC_WorldStatic), Params))
				{
					break;
				}
				if (IsLand(Hit))
				{
					Ground = Hit.ImpactPoint.Z;
					Heights[Index] = static_cast<int16>(FMath::Clamp(FMath::RoundToInt(Ground / 10), -32000, 32000));
					break;
				}
				if (!Hit.GetComponent())
				{
					break;
				}
				Params.AddIgnoredComponent(Hit.GetComponent());
			}
			for (const TPair<AFGWaterVolume*, FBox>& Water : Waters)
			{
				const double Level = Water.Value.IsInsideXY(FVector(At, 0)) && Water.Value.Max.Z > Ground ? SurfaceOf(Water.Key, Water.Value, At) : -1e6;
				if (Level > Ground)
				{
					Levels[Index] = FMath::Max(Levels[Index], static_cast<int16>(FMath::Clamp(FMath::RoundToInt(Level / 10), -32000, 32000)));
				}
			}
			// Such a picture also lies over dry valleys, where the game hides it. It is only believed where there is no ground at all, as in the sea.
			for (const FSheet* Sheet : bWhole && Ground < -9e5 ? Near : TArray<const FSheet*>())
			{
				const FTransform& Transform = Sheet->Component->GetComponentTransform();
				const FVector Middle = Sheet->Box.GetCenter();
				const double Level = Sheet->Around.GetCenter().Z;
				const FVector Local = Transform.InverseTransformPosition(FVector(At, Level));
				if (Sheet->Box.IsInsideXY(FVector(Local.X, Local.Y, Middle.Z)))
				{
					Levels[Index] = FMath::Max(Levels[Index], static_cast<int16>(FMath::Clamp(FMath::RoundToInt(Level / 10), -32000, 32000)));
				}
			}
		}
		Out.SetBoolField(TEXT("ready"), true);
		Out.SetBoolField(TEXT("sure"), true); // water that is not told here does not exist
		Out.SetStringField(TEXT("height"), Samples(Heights));
		Out.SetStringField(TEXT("water"), Samples(Levels));
		return FString();
	}
}

FString LiveActions::Run(const FJsonObject& In, FJsonObject& Out)
{
	static const TMap<FString, FAction> Actions = {
		{TEXT("state"), &State}, {TEXT("items"), &Items}, {TEXT("inventory"), &Inventory}, {TEXT("give"), &Give}, {TEXT("take"), &Take},
		{TEXT("teleport"), &Teleport}, {TEXT("heal"), &Heal}, {TEXT("dismantle"), &Dismantle}, {TEXT("schematics"), &Schematics},
		{TEXT("unlock"), &Unlock}, {TEXT("coupons"), &Coupons}, {TEXT("time"), &Time}, {TEXT("terrain"), &Terrain},
		{TEXT("cheats"), &Cheats}, {TEXT("cheat"), &Cheat}, {TEXT("rules"), &Rules}, {TEXT("rule"), &Rule}, {TEXT("power"), &Power}, {TEXT("life"), &Life},
		{TEXT("spawn"), &Spawn}, {TEXT("hunt"), &Hunt}, {TEXT("machine"), &Machine}, {TEXT("place"), &Place},
	};
	const FAction* Action = Actions.Find(Text(In, TEXT("action")));
	if (!Action)
	{
		return TEXT("bad_action");
	}
	UWorld* World = GameWorld();
	return World ? (*Action)(World, In, Out) : FString(TEXT("not_ready"));
}
