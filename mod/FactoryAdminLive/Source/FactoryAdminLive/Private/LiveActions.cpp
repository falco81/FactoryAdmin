#include "LiveActions.h"

#include "Buildables/FGBuildable.h"
#include "Buildables/FGBuildableStorage.h"
#include "Dom/JsonObject.h"
#include "Dom/JsonValue.h"
#include "Components/PrimitiveComponent.h"
#include "Components/SceneComponent.h"
#include "Engine/Engine.h"
#include "Engine/World.h"
#include "EngineUtils.h"
#include "FGCharacterPlayer.h"
#include "FGDismantleInterface.h"
#include "FGHealthComponent.h"
#include "FGInventoryComponent.h"
#include "FGPlayerState.h"
#include "FGResourceSinkSubsystem.h"
#include "FGSchematic.h"
#include "FGSchematicManager.h"
#include "FGTimeSubsystem.h"
#include "FGWaterVolume.h"
#include "GameFramework/Pawn.h"
#include "GameFramework/PlayerController.h"
#include "GameFramework/PlayerState.h"
#include "Misc/Base64.h"
#include "Misc/Crc.h"
#include "Registry/ModContentRegistry.h"
#include "Resources/FGItemDescriptor.h"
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
					One->SetNumberField(TEXT("health"), Health->GetCurrentHealth());
					One->SetNumberField(TEXT("most"), Health->GetMaxHealth());
				}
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

	/** Heights of a square of land and of the water above it, in tenths of a metre. -32768 is not known. */
	FString Terrain(UWorld* World, const FJsonObject& In, FJsonObject& Out)
	{
		bool bStop = false, bLoad = false, bNow = false;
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
			Out.SetBoolField(TEXT("area"), bArea);
			Out.SetBoolField(TEXT("complete"), bComplete);
			if (!bNow && !bComplete)
			{
				Out.SetBoolField(TEXT("ready"), false);
				return FString();
			}
		}
		const FBox Square(FVector(X, Y, -1e6), FVector(X + Size * Step, Y + Size * Step, 1e6));
		TArray<TPair<AFGWaterVolume*, double>> Waters;
		for (TActorIterator<AFGWaterVolume> It(World); It; ++It)
		{
			const FBox Box = It->GetComponentsBoundingBox(true);
			if (Box.IsValid && Box.Intersect(Square))
			{
				Waters.Emplace(*It, Box.Max.Z);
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
			for (const TPair<AFGWaterVolume*, double>& Water : Waters)
			{
				if (Water.Value > Ground && Water.Key->EncompassesPoint(FVector(At, Water.Value - 10)))
				{
					Levels[Index] = FMath::Max(Levels[Index], static_cast<int16>(FMath::Clamp(FMath::RoundToInt(Water.Value / 10), -32000, 32000)));
				}
			}
		}
		Out.SetBoolField(TEXT("ready"), true);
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
	};
	const FAction* Action = Actions.Find(Text(In, TEXT("action")));
	if (!Action)
	{
		return TEXT("bad_action");
	}
	UWorld* World = GameWorld();
	return World ? (*Action)(World, In, Out) : FString(TEXT("not_ready"));
}
