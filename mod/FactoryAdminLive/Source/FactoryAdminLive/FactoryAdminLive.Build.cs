using UnrealBuildTool;

public class FactoryAdminLive : ModuleRules
{
	public FactoryAdminLive(ReadOnlyTargetRules Target) : base(Target)
	{
		PCHUsage = PCHUsageMode.UseExplicitOrSharedPCHs;
		CppStandard = CppStandardVersion.Cpp20;
		PrivateDependencyModuleNames.AddRange(new[] { "Core", "CoreUObject", "Engine", "AIModule", "FactoryGame", "HTTPServer", "Json", "NavigationSystem", "Networking", "Sockets", "SML" });
	}
}
