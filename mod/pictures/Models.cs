// Takes the shapes and surfaces of buildings out of the installed game for the 3D map of the own server.
// The modding project knows what a building consists of, where its parts are and what they are painted with. The shapes and textures
// themselves are only in the game. Like the pictures they stay on this computer and in the package for the own server.
//
// models.json: {"materials": [{t, m, k, c, r}], "classes": {"Build_X": {"f": "Build_X.bin", "way": true}}}, way: it is stretched along its length
//   t texture, m masks of it (red shade, green first paint, blue second paint), k 0 one texture, 1 layers one below another, 2 only the colour c, 3 glass,
//   4 a texture with holes, 5 a rock: t from all sides and m on what faces up, w metres of one repetition of both, r 1 every other repetition is mirrored
// Build_X.bin: length of the head (uint32), the head as JSON {"low", "size", "lods": [{"v": [at, count], "i": [at, count, bytes of one], "parts": [[material, from, count]]}]},
//   then the numbers; a corner is x y z and the rest of z (int16, 32767 is the whole size, the rest is in parts of 1/32767), nx ny nz 0 (int8), u v (half)

using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using CUE4Parse.FileProvider;
using CUE4Parse.UE4.Assets;
using CUE4Parse.UE4.Assets.Exports;
using CUE4Parse.UE4.Assets.Exports.Material;
using CUE4Parse.UE4.Assets.Exports.SkeletalMesh;
using CUE4Parse.UE4.Assets.Exports.StaticMesh;
using CUE4Parse.UE4.Assets.Objects;
using CUE4Parse.UE4.Assets.Readers;
using CUE4Parse.UE4.Objects.Core.Math;
using CUE4Parse.UE4.Objects.UObject;
using CUE4Parse.UE4.Versions;

// The place where the shape begins is searched for, because what is before it has changed with versions of the engine.
public class GameMesh : UObject
{
    public FStaticMeshLODResources[] Levels = [];

    public override void Deserialize(FAssetArchive Ar, long validPos)
    {
        if (Ar.Owner is not IoPackage) // a mesh of the modding project says what it is painted with
        {
            base.Deserialize(Ar, validPos);
            Ar.Position = validPos;
            return;
        }
        long from = Ar.Position;
        try
        {
            base.Deserialize(Ar, validPos); // what it is painted with
        }
        catch (Exception)
        {
            // then the project says it
        }
        Ar.Position = from;
        var b = Ar.ReadBytes((int)(validPos - from));
        int Int(int at) => BitConverter.ToInt32(b, at);
        bool Reference(int at) => Math.Abs((long)Int(at)) < 20000;
        for (int at = 0; at + 40 < b.Length && at < 1 << 16; at++)
        {
            // marks of what was left out, "made for the game", collision, navigation, 16 bytes of an identifier, sockets
            if ((b[at] & 1) == 0 || b[at] > 15 || Int(at + 2) != 1 || !Reference(at + 6) || !Reference(at + 10)) continue;
            int sockets = Int(at + 30);
            if (sockets is < 0 or > 1000 || at + 38 + sockets * 4 > b.Length || !Enumerable.Range(0, sockets).All(i => Reference(at + 34 + i * 4))) continue;
            int levels = Int(at + 34 + sockets * 4);
            if (levels is < 1 or > 8) continue;
            var list = new List<FStaticMeshLODResources>();
            try
            {
                Ar.Position = from + at + 38 + sockets * 4;
                for (int i = 0; i < levels; i++) list.Add(new FStaticMeshLODResources(Ar));
            }
            catch (Exception)
            {
                // it only looked like the beginning, or a coarser level is not readable
            }
            Levels = list.Where(Sound).ToArray();
            if (Levels.Length > 0) break;
        }
        Ar.Position = validPos;
    }

    static bool Sound(FStaticMeshLODResources x)
    {
        if (x.SkipLod || x.Sections.Length is < 1 or > 100) return false;
        int corners = x.PositionVertexBuffer!.Verts.Length, numbers = x.IndexBuffer!.Buffer!.Length;
        return corners > 2 && x.VertexBuffer!.UV.Length == corners && x.Sections.All(s => s.FirstIndex >= 0 && s.NumTriangles >= 0 && s.FirstIndex + (long)s.NumTriangles * 3 <= numbers)
            && x.PositionVertexBuffer.Verts.All(v => Math.Abs(v.X) < 1e5 && Math.Abs(v.Y) < 1e5 && Math.Abs(v.Z) < 1e5);
    }
}

// A mesh in one form, whatever it was in the game: a thing that stands still or one that moves.
public record Level(FVector[] At, FVector[] Up, float[] U, float[] V, uint[] Index, List<(int Slot, int First, int Triangles)> Sections);
public record Form(List<Level> Levels, List<string> Slots);
public record Part(string Name, string Mesh, FTransform At, List<string> Paint);
public record Skin(string Texture, string Mask, int Kind, float[] Colour, bool Old);

public class Models(Func<string, IPackage?> shipped, string content, string target, Func<string, int, byte[]?> texture, Func<string, string, bool, byte[]?> mask)
{
    const int Near = 14000, Far = 900, Most = 80000; // triangles of a building from near and from far, more than the last is not taken

    readonly DefaultFileProvider project = Project(content);
    readonly Dictionary<string, Form?> meshes = [];
    readonly Dictionary<string, (List<Part>, string)> buildings = [];
    readonly Dictionary<string, Skin> skins = [];
    readonly Dictionary<string, int> numbers = [];
    readonly List<object> materials = [];
    readonly Dictionary<string, int> lost = [];
    readonly Dictionary<string, int> natural = [];
    readonly Dictionary<string, string> kept = [];
    readonly Dictionary<string, float> radii = [];

    static DefaultFileProvider Project(string content)
    {
        var p = new DefaultFileProvider(content, SearchOption.AllDirectories, new VersionContainer(EGame.GAME_UE5_6), StringComparer.OrdinalIgnoreCase);
        p.Initialize();
        return p;
    }

    public int Take()
    {
        Directory.CreateDirectory(target);
        var classes = new SortedDictionary<string, object>(StringComparer.Ordinal);
        int all = 0;
        void Keep(string name, byte[] made, bool way)
        {
            File.WriteAllBytes(Path.Combine(target, name + ".bin"), made);
            classes[name] = way ? new { f = name + ".bin", way = true } : new { f = name + ".bin" };
        }
        foreach (var file in project.Files.Values.Where(f => Regex.IsMatch(f.Path, @"/FactoryGame/.*/(Build_[^/]+|BP_(Truck|Tractor|Explorer|Golfcart|GolfcartGold|Cyberwagon|DroneTransport|Locomotive|FreightWagon))\.uasset$", RegexOptions.IgnoreCase)).OrderBy(f => f.Path, StringComparer.Ordinal))
        {
            all++;
            string name = file.NameWithoutExtension;
            try
            {
                var (parts, way) = Building(Short(file.Path));
                if (way != "") parts = [new Part("way", way, new FTransform(FVector.ZeroVector), [])];
                if (parts.Count == 0)
                {
                    Lose("no parts: " + name);
                    continue;
                }
                if (name == "Build_SpaceElevator") parts = Raised(parts);
                if (Make(parts, Number, Near, Far) is { } made) Keep(name, made, way != "");
                if (name.StartsWith("Build_ConveyorLift") && way != "") Heads(file.Path, name);
            }
            catch (Exception e) // one building less is no reason to lose the others
            {
                Lose(e.GetType().Name + ": " + e.Message.ReplaceLineEndings(" "));
            }
        }
        // Both ends of a lift. When it goes down, they change places and each has to look where the other one would.
        void Heads(string path, string name)
        {
            string bottom = Said(Short(path), "mBottomMesh"), top = Said(Short(path), "mTopMesh");
            if (Mesh(bottom) == null || Mesh(top) == null) return;
            var (a, b) = Box(bottom);
            var (c, d) = Box(top);
            bool other = a.X + b.X > 0 != c.X + d.X > 0;
            Console.WriteLine($"{name}: bottom {a} to {b}, top {c} to {d}{(other ? ", they look apart" : "")}");
            var turned = new FTransform(new FRotator(0, other ? 180 : 0, 0), FVector.ZeroVector, FVector.OneVector);
            foreach (var (end, mesh, at) in new[] { ("_Bottom", bottom, false), ("_Top", top, false), ("_BottomEnd", bottom, true), ("_TopStart", top, true) })
            {
                if (Make([new Part("head", mesh, at ? turned : new FTransform(FVector.ZeroVector), [])], Number, Near, Far) is { } made) Keep(name + end, made, false);
            }
        }
        // The station high over the Space Elevator grows with the phases of the game. Its meshes are named by them, their size is in the blueprint.
        for (int phase = 0; phase < 6; phase++)
        {
            var part = new Part("station", $"Buildable/Factory/ProjectAssembly/Mesh/SM_ProjectAssembly_Phase_0{phase}", new FTransform(FRotator.ZeroRotator, FVector.ZeroVector, new FVector(6350, 6350, 6350)), []);
            if (Make([part], Number, 60000, 4000) is { } made) Keep("BP_ProjectAssembly_" + phase, made, false);
        }
        Report();
        Console.WriteLine($"{classes.Count} models of {all} buildings, {materials.Count} surfaces");
        if (classes.Count == 0) return 1;
        File.WriteAllText(Path.Combine(target, "models.json"), JsonSerializer.Serialize(new { materials, classes }));
        return 0;
    }

    const float Station = 23500; // metres, so high is the station that the rope of the elevator ends at

    // The middle parts of the Space Elevator hang under their origin, the game lifts them to where the rope begins.
    List<Part> Raised(List<Part> parts)
    {
        if (parts.FirstOrDefault(p => p.Mesh.Contains("UpperLine")) is not { } rope || Mesh(rope.Mesh) == null) return parts;
        float begins = Box(rope.Mesh).Low.Z * rope.At.Scale3D.Z;
        Console.WriteLine($"the rope of the elevator begins at {begins / 100:0} m");
        return parts.Select(p =>
        {
            if (!p.Mesh.Contains("MidPart") || Mesh(p.Mesh) == null) return p;
            var (low, high) = Box(p.Mesh);
            Console.WriteLine($"{p.Name}: {low.Z / 100:0} to {high.Z / 100:0} m");
            return low.Z > -10000 ? p : p with { At = p.At * new FTransform(new FVector(0, 0, begins)) };
        }).ToList();
    }

    void Lose(string why) => lost[why] = lost.GetValueOrDefault(why) + 1;

    // ---- what the project says ----

    // "/Game/FactoryGame/A/B.B", "Content/FactoryGame/A/B.uasset" and "FactoryGame/Content/FactoryGame/A/B" are all A/B.
    public static string Short(string? path)
    {
        path = (path ?? "").Replace('\\', '/').Trim('/');
        int slash = path.LastIndexOf('/'), dot = path.IndexOf('.', slash + 1);
        if (dot >= 0) path = path[..dot];
        foreach (var start in new[] { "Game/FactoryGame/", "FactoryGame/Content/FactoryGame/", "Content/FactoryGame/" })
        {
            if (path.StartsWith(start, StringComparison.OrdinalIgnoreCase)) return path[start.Length..];
        }
        return "";
    }

    public static string Named(FPackageIndex? x) => x is { IsNull: false } ? Short(x.ResolvedObject?.GetPathName()) : "";

    readonly Dictionary<string, UObject?> games = [];

    // A material as it is in the game itself. In the project many of them are only substitutes.
    UObject? InGame(string path)
    {
        if (path == "") return null;
        if (games.TryGetValue(path, out var known)) return known;
        UObject? found = null;
        try
        {
            found = shipped(path)?.GetExports().FirstOrDefault(IsMaterial);
        }
        catch (Exception e)
        {
            Lose("material not read: " + e.GetType().Name);
        }
        return games[path] = found;
    }

    static bool IsMaterial(UObject x) => x.Class?.Name.ToString() is "Material" or "MaterialInstanceConstant";

    static string MeshOf(UObject x)
    {
        foreach (var name in new[] { "StaticMesh", "SkinnedAsset", "SkeletalMesh" })
        {
            if (Named(x.GetOrDefault<FPackageIndex?>(name)) is { Length: > 0 } mesh) return mesh;
        }
        return "";
    }

    IPackage? Asset(string path) => path != "" && project.TryLoadPackage($"Content/FactoryGame/{path}.uasset", out var p) ? p : null;

    static FTransform Place(UObject o) => new(o.GetOrDefault("RelativeRotation", FRotator.ZeroRotator), o.GetOrDefault("RelativeLocation", FVector.ZeroVector), o.GetOrDefault("RelativeScale3D", FVector.OneVector));

    static bool Placed(UObject o) => o.Properties.Any(p => p.Name.Text.StartsWith("Relative"));

    (List<Part> Parts, string Way) Building(string path)
    {
        if (buildings.TryGetValue(path, out var known)) return known;
        buildings[path] = ([], "");
        if (Asset(path) is not { } asset) return ([], "");
        var exports = asset.GetExports().ToList();
        var made = exports.OfType<UStruct>().FirstOrDefault(x => x.Name.EndsWith("_C") && x.Class?.Name.ToString().EndsWith("GeneratedClass") == true);
        var plain = exports.FirstOrDefault(x => x.Name.StartsWith("Default__"));
        if (made == null || plain == null) return ([], "");
        var (parts, way) = Building(Named(made.SuperStruct));
        parts = [.. parts];
        if (Named(plain.GetOrDefault<FPackageIndex?>("mMesh")) is { Length: > 0 } along && along != path) way = along;

        // What belongs under what: nodes of the blueprint, and links between parts that come from the code of the game.
        var above = new Dictionary<UObject, UObject>();
        foreach (var node in exports.Where(x => x.Class?.Name.ToString() == "SCS_Node"))
        {
            var part = node.GetOrDefault<FPackageIndex?>("ComponentTemplate")?.Load();
            foreach (var child in node.GetOrDefault("ChildNodes", Array.Empty<FPackageIndex>()))
            {
                if (part != null && child.Load()?.GetOrDefault<FPackageIndex?>("ComponentTemplate")?.Load() is { } under) above[under] = part;
            }
        }
        foreach (var x in exports)
        {
            if (!above.ContainsKey(x) && x.GetOrDefault<FPackageIndex?>("AttachParent")?.Load() is { } over) above[x] = over;
        }

        // The code of the game puts some buildings together from meshes that are only named here.
        var mine = new List<Part>();
        FTransform Up(float z) => new(new FVector(0, 0, z));
        var pole = plain.GetOrDefault("mPoleVariations", Array.Empty<FStructFallback>()).FirstOrDefault();
        float tall = pole?.GetOrDefault("Height", 0f) ?? 0;
        if (Named(pole?.GetOrDefault<FPackageIndex?>("StaticMesh")) is { Length: > 0 } stick) mine.Add(new Part("pole", stick, Up(0), []));
        if (plain.GetOrDefault<FStructFallback?>("mSupportMeshInstanceData") is { } head && Named(head.GetOrDefault<FPackageIndex?>("StaticMesh")) is { Length: > 0 } support)
        {
            mine.Add(new Part("support", support, head.GetOrDefault("RelativeTransform", Up(0)) * Up(tall), []));
        }
        if (Named(plain.GetOrDefault<FPackageIndex?>("mCapMesh")) is { Length: > 0 } cap) mine.Add(new Part("cap", cap, Up(0), []));
        if (Named(plain.GetOrDefault<FPackageIndex?>("mMidMesh")) is { Length: > 0 } mid && Regex.IsMatch(path, "ConveyorLift")) way = mid;
        if (Named(plain.GetOrDefault<FPackageIndex?>("mLadderSegmentMesh")) is { Length: > 0 } rungs) way = rungs;
        parts.RemoveAll(x => mine.Any(m => m.Name == x.Name));
        if (plain.GetOrDefault<FPackageIndex?>("mInstanceDataCDO")?.Load() is { } data)
        {
            int n = 0;
            foreach (var x in data.GetOrDefault("Instances", Array.Empty<FStructFallback>()))
            {
                var mesh = Named(x.GetOrDefault<FPackageIndex?>("StaticMesh"));
                var at = x.GetOrDefault("RelativeTransform", new FTransform(FVector.ZeroVector));
                if (mesh != "") mine.Add(new Part($"instance {n++}", mesh, at, x.GetOrDefault("OverridenMaterials", Array.Empty<FPackageIndex>()).Select(Named).ToList()));
            }
        }
        if (mine.Count > 0) parts.RemoveAll(x => x.Name.StartsWith("instance "));
        foreach (var x in exports)
        {
            var mesh = MeshOf(x);
            var old = parts.FirstOrDefault(p => p.Name == x.Name);
            if (x.Class?.Name.ToString() is null or "StaticMesh" or "SkeletalMesh" || mesh == "" && old == null) continue;
            if (!x.GetOrDefault("bVisible", true) || x.GetOrDefault("bHiddenInGame", false) || Regex.IsMatch(x.Name + " " + mesh, "Fog|Hologram|BuildEffect|Preview|Highlight|Clearance|Arrow|Imposter|Collision|LightShaft|Spotlight|/Cube$|/Plane$", RegexOptions.IgnoreCase))
            {
                if (old != null) parts.Remove(old);
                continue;
            }
            var at = Place(x);
            for (UObject? o = x; above.TryGetValue(o, out var up); o = up)
            {
                at *= Place(up);
                if (ReferenceEquals(up, x)) break;
            }
            var paint = x.GetOrDefault("OverrideMaterials", Array.Empty<FPackageIndex>()).Select(Named).ToList();
            if (old != null)
            {
                parts.Remove(old);
                old = old with { Mesh = mesh == "" ? old.Mesh : mesh, At = Placed(x) ? at : old.At, Paint = paint.Count > 0 ? paint : old.Paint };
            }
            mine.Add(old ?? new Part(x.Name, mesh, at, paint));
        }
        // Buildings that can be drawn in bulk have the same mesh twice, as an instance and as a part.
        foreach (var x in mine)
        {
            if (!parts.Concat(mine.TakeWhile(p => p != x)).Any(p => p.Mesh == x.Mesh && (p.At.Translation - x.At.Translation).Size() < 5 && (p.Name.StartsWith("instance ") || p.Name == x.Name))) parts.Add(x);
        }
        // Vehicles have a still mesh for the distance next to the one that moves.
        if (path.Contains("/BP_") && parts.Any(p => p.Mesh.Contains("/SK_"))) parts.RemoveAll(p => Regex.IsMatch(p.Mesh, @"_static$|_LOD\d", RegexOptions.IgnoreCase));
        return buildings[path] = (parts, way);
    }

    // What a building or that which it was made from says about a mesh.
    string Said(string path, string name)
    {
        for (int i = 0; i < 6 && Asset(path) is { } asset; i++)
        {
            var exports = asset.GetExports().ToList();
            if (Named(exports.FirstOrDefault(x => x.Name.StartsWith("Default__"))?.GetOrDefault<FPackageIndex?>(name)) is { Length: > 0 } mesh) return mesh;
            path = Named(exports.OfType<UStruct>().FirstOrDefault(x => x.Class?.Name.ToString().EndsWith("GeneratedClass") == true)?.SuperStruct);
        }
        return "";
    }

    static float[] Seen(FLinearColor x) => new[] { x.R, x.G, x.B }.Select(x => (float)Math.Round(Math.Pow(Math.Clamp(x, 0, 1), 1 / 2.2), 3)).ToArray();

    static bool Real(string texture) => texture != "" && !Regex.IsMatch(texture, @"/(TX_)?Default[^/]*$", RegexOptions.IgnoreCase);

    // Everything that a material and those that it was made from say: the game first. What it does not have, the project says.
    // Own are textures that were chosen for this material, not those that the first of the chain has for all.
    (Dictionary<string, string> Textures, Dictionary<string, FLinearColor> Colours, Dictionary<string, bool> Switches, List<string> Chain, string Blend, HashSet<string> Own) Says(string path)
    {
        var textures = new Dictionary<string, string>();
        var colours = new Dictionary<string, FLinearColor>();
        var switches = new Dictionary<string, bool>();
        var chain = new List<string>();
        var own = new HashSet<string>();
        string at = path, blend = "";
        for (int i = 0; i < 12; i++)
        {
            var game = InGame(at);
            var local = Asset(at)?.GetExports().FirstOrDefault(IsMaterial);
            if ((game ?? local) is not { } first) break;
            chain.Add(at);
            bool instance = first.Class?.Name.ToString() == "MaterialInstanceConstant";
            // the first of a chain has names of its textures only in the project
            foreach (var m in game != null && !instance && local != null ? [game, local] : new[] { first }) Read(m, instance);
            at = Named(first.GetOrDefault<FPackageIndex?>("Parent"));
        }
        if (chain.Count == 0) chain.Add(path);
        return (textures, colours, switches, chain, blend, own);

        void Read(UObject m, bool instance)
        {
            static string Of(FStructFallback x) => x.GetOrDefault<FStructFallback?>("ParameterInfo")?.GetOrDefault<FName>("Name").Text ?? "";
            foreach (var x in m.GetOrDefault("TextureParameterValues", Array.Empty<FStructFallback>()))
            {
                string name = Of(x), t = Named(x.GetOrDefault<FPackageIndex?>("ParameterValue"));
                if (t != "" && textures.TryAdd(name, t) && instance) own.Add(name);
            }
            foreach (var x in m.GetOrDefault("VectorParameterValues", Array.Empty<FStructFallback>())) colours.TryAdd(Of(x), x.GetOrDefault<FLinearColor>("ParameterValue"));
            foreach (var x in m.GetOrDefault<FStructFallback?>("StaticParametersRuntime")?.GetOrDefault("StaticSwitchParameters", Array.Empty<FStructFallback>()) ?? []) switches.TryAdd(Of(x), x.GetOrDefault<bool>("Value"));
            foreach (var x in m.Owner!.GetExports().Where(x => x.Class?.Name.ToString().StartsWith("MaterialExpressionTextureSample") == true))
            {
                if (Named(x.GetOrDefault<FPackageIndex?>("Texture")) is { Length: > 0 } t) textures.TryAdd(x.GetOrDefault<FName>("ParameterName").Text is { Length: > 0 } n && n != "None" ? n : "sample " + t, t);
            }
            foreach (var x in new[] { m.GetOrDefault<FStructFallback?>("BasePropertyOverrides")?.Properties, m.Properties })
            {
                if (blend == "") blend = x?.FirstOrDefault(p => p.Name.Text == "BlendMode")?.Tag?.GenericValue?.ToString() ?? "";
            }
            if (m is UMaterial { ReferencedTextures: { } all }) foreach (var x in all) if (Named(x) is { Length: > 0 } t) textures.TryAdd("sample " + t, t);
        }
    }

    // The texture that a parameter has. Those of virtual textures count only when they were chosen for this material.
    static string Chosen(Dictionary<string, string> textures, HashSet<string> own, string parameter)
    {
        bool Fits(string name, string start) => Regex.IsMatch(name, start + "(" + parameter + ")", RegexOptions.IgnoreCase);
        return textures.Where(x => own.Contains(x.Key) && Real(x.Value) && Fits(x.Key, "^(VT[-_ ]?)?")).Select(x => x.Value).FirstOrDefault()
            ?? textures.Where(x => Real(x.Value) && Fits(x.Key, "^")).Select(x => x.Value).FirstOrDefault() ?? "";
    }

    // The paint of a material: what it does not say itself, the material that it was made from says.
    Skin Paint(string path)
    {
        if (skins.TryGetValue(path, out var known)) return known;
        var (textures, colours, switches, chain, _, own) = Says(path);
        string last = chain[^1];
        string Find(string parameter, string file) => Chosen(textures, own, parameter) is { Length: > 0 } t ? t
            : textures.Values.FirstOrDefault(x => Real(x) && Regex.IsMatch(x, "^(Buildable|Resource|Equipment|Character|World|Prototype|Events)/|/TX_FactoryLod", RegexOptions.IgnoreCase) && Regex.IsMatch(x, file, RegexOptions.IgnoreCase)) ?? "";
        string colour = Find("Albedo|Base ?Colou?r|Diffuse|BC", "_(BC|Alb|Albedo|D|BaseColor)(_|$)"), masks = Find("(AO ?Masks?|Mask ?AO)$", "_AOMasks?$");
        var tint = colours.Where(x => Regex.IsMatch(x.Key, "colou?r|tint", RegexOptions.IgnoreCase) && !Regex.IsMatch(x.Key, "emis|light|glow", RegexOptions.IgnoreCase)).Select(x => (FLinearColor?)x.Value).FirstOrDefault() ?? new FLinearColor(0.25f, 0.27f, 0.3f, 1);
        var rgb = Seen(tint);
        bool paint = switches.GetValueOrDefault("CanBePainted", true), old = switches.GetValueOrDefault("bUseLegacyPaintTextures", !Regex.IsMatch(last, "BakedStencil"));
        int kind = Regex.IsMatch(path, "Glass|Window", RegexOptions.IgnoreCase) ? 3 : last.EndsWith("MM_Factory_Array") ? 1 : colour == "" ? 2 : 0;
        return skins[path] = new Skin(kind > 1 ? "" : colour, !paint || kind != 0 || !old && masks == "" ? "" : masks == "" ? colour : masks, kind, rgb, old || masks == "");
    }

    int Number(string path)
    {
        var skin = Paint(path);
        string key = JsonSerializer.Serialize(new { skin.Texture, skin.Mask, skin.Kind, Colour = skin.Kind > 1 ? skin.Colour : null, skin.Old });
        if (numbers.TryGetValue(key, out int n)) return n;
        string Save(string of, string end, byte[]? picture)
        {
            if (picture == null) return "";
            string name = $"{numbers.Count}_{Regex.Replace(of[(of.LastIndexOf('/') + 1)..], @"[^A-Za-z0-9_\-]", "_")}{end}.png";
            File.WriteAllBytes(Path.Combine(target, name), picture);
            return name;
        }
        bool mirrored = Asset(skin.Texture)?.GetExports().Any(x => x.Properties.Any(p => p.Name.Text == "AddressX" && p.Tag?.ToString().Contains("Mirror") == true)) == true;
        string t = skin.Texture == "" ? "" : Save(skin.Texture, "", texture(skin.Texture, skin.Kind == 1 ? 256 : 512));
        if (t == "" && skin.Kind < 3) Lose(path == "" ? "a part that says no surface" : $"surface without a texture: {path} < {string.Join(" < ", Says(path).Chain.Skip(1).Select(x => x[(x.LastIndexOf('/') + 1)..]))}");
        string m = t == "" || skin.Mask == "" ? "" : Save(skin.Mask, "_m", mask(skin.Mask, skin.Texture, skin.Old));
        materials.Add(new { t, m, k = t == "" && skin.Kind < 2 ? 2 : skin.Kind, c = skin.Colour, r = mirrored ? 1 : 0 });
        return numbers[key] = numbers.Count;
    }

    // ---- nature ----

    const string Tiles = "World/Environment/Landscape/Texture/Tiles/";

    // What grows and lies in the world. Rocks have no own colours, they get them from two textures that lie over the whole world. -1: it is not to be drawn.
    public int Natural(string path)
    {
        if (natural.TryGetValue(path, out int known)) return known;
        if (path == "" || Regex.IsMatch(path, @"Decal|Fog|Hologram|Invisible|Imposter|Billboard|_BB|LightShaft|Water|CaveHole|MissingMaterial|Emissive_?Plane|Cloud|/Sky/|RainOc|/DayNight/", RegexOptions.IgnoreCase)) return natural[path] = -1;
        var (textures, colours, _, chain, blend, own) = Says(path);
        if (Regex.IsMatch(blend, "Translucent|Additive|Modulate")) return natural[path] = -1;
        string all = string.Join(" ", chain);
        string Tile(string x) => x.StartsWith(Tiles) ? x : "";
        var tint = colours.Where(x => Regex.IsMatch(x.Key, "^(Colou?r ?Tint|Rock Base Color|Albedo Tint)$", RegexOptions.IgnoreCase)).Select(x => (FLinearColor?)x.Value).FirstOrDefault() ?? new FLinearColor(1, 1, 1, 1);
        string t, m = "";
        int kind = 5;
        float[] wide = [10, 5];
        if (all.Contains("/DesertRock_WA"))
        {
            t = "World/Environment/Rock/DesertRock/Texture/TX_DesertRock_Rough_01_Alb";
            if (all.Contains("Sandy")) m = Tiles + "Sand/TX_Sand_BC";
        }
        else if (all.Contains("/Rock_WA"))
        {
            t = "World/Environment/Rock/Cliff/Textures/CliffSediment/Cliff_Sediment_Alb";
            m = Tile(textures.GetValueOrDefault("Albedo", ""));
            if (m == "") m = Tiles + "RedJungle/TX_Grass_RedJungle_01_Alb";
            wide = [24, 4];
        }
        else if (all.Contains("/MM_Arc_01"))
        {
            t = textures.GetValueOrDefault("Detail albedo", "World/Environment/Rock/Arc/Texture/Textures/TX_Arc_Rock_BC");
            m = Regex.IsMatch(path, "Red", RegexOptions.IgnoreCase) ? Tiles + "GrassRed/TX_GrassRed_01_Alb" : path.Contains("Grass") ? Tiles + "Grass/TX_Grass_01_Alb" : path.Contains("Forest") ? Tiles + "Forest/TX_Forest_01_Alb" : path.Contains("Desert") ? Tiles + "Sand/TX_Sand_BC" : "";
        }
        else
        {
            t = Chosen(textures, own, @"((Grass )?Albedo( ?\(RGB.*)?|Base ?Colou?r|Diffuse|BC)$") is { Length: > 0 } chosen ? chosen
                : textures.Values.FirstOrDefault(x => Real(x) && Regex.IsMatch(x, "_(BC|Alb|Albedo|D|BaseColor|Diffuse)(_|$)", RegexOptions.IgnoreCase)) ?? "";
            kind = blend.Contains("Masked") || Regex.IsMatch(all, "Grass_Master|Foliage_Master") ? 4 : 0;
            if (t == "")
            {
                kind = 2;
                if (tint.R >= 1) tint = colours.Where(x => Regex.IsMatch(x.Key, "colou?r", RegexOptions.IgnoreCase) && !Regex.IsMatch(x.Key, "emis|light|glow", RegexOptions.IgnoreCase)).Select(x => (FLinearColor?)x.Value).FirstOrDefault() ?? new FLinearColor(0.2f, 0.17f, 0.14f, 1);
            }
        }
        string key = JsonSerializer.Serialize(new { t, m, kind, Colour = Seen(tint) });
        if (numbers.TryGetValue(key, out int n)) return natural[path] = n;
        string picture = Kept(t, kind == 4), top = Kept(m, false);
        if (picture == "" && kind != 2) Lose("surface without a texture: " + path);
        var colour = Seen(tint);
        if (picture == "" && kind != 2) colour = colour.Zip(new[] { 0.45f, 0.41f, 0.36f }, (a, b) => a * b).ToArray();
        materials.Add(new { t = picture, m = top, k = picture == "" ? 2 : kind, c = colour, r = 0, w = wide });
        return natural[path] = numbers[key] = numbers.Count;
    }

    // One texture is in one file, even when more surfaces use it.
    string Kept(string path, bool holes)
    {
        if (path == "") return "";
        string key = path + holes;
        if (kept.TryGetValue(key, out var name)) return name;
        var picture = holes ? mask(path, "holes", false) : texture(path, 512);
        if (picture == null) return kept[key] = "";
        name = $"t{kept.Count}_{Regex.Replace(path[(path.LastIndexOf('/') + 1)..], @"[^A-Za-z0-9_\-]", "_")}.png";
        File.WriteAllBytes(Path.Combine(target, name), picture);
        return kept[key] = name;
    }

    // Half the diagonal of a mesh in metres, 0 when it cannot be read.
    public float Radius(string path)
    {
        if (radii.TryGetValue(path, out float known)) return known;
        var verts = Mesh(path)?.Levels[0].At;
        if (verts == null) return radii[path] = 0;
        var size = new FVector(verts.Max(v => v.X) - verts.Min(v => v.X), verts.Max(v => v.Y) - verts.Min(v => v.Y), verts.Max(v => v.Z) - verts.Min(v => v.Z));
        return radii[path] = size.Size() * 0.005f;
    }

    // The box around a mesh in its own axes, in centimetres.
    public (FVector Low, FVector High) Box(string path)
    {
        var verts = Mesh(path)!.Levels[0].At;
        return (new FVector(verts.Min(v => v.X), verts.Min(v => v.Y), verts.Min(v => v.Z)), new FVector(verts.Max(v => v.X), verts.Max(v => v.Y), verts.Max(v => v.Z)));
    }

    // A single mesh of the world with the surfaces that it has there.
    public bool Single(string mesh, List<string> paint, string file)
    {
        var made = Make([new Part("", mesh, new FTransform(FVector.ZeroVector), paint)], Natural, 7000, 500);
        if (made != null) File.WriteAllBytes(Path.Combine(target, file), made);
        return made != null;
    }

    public List<object> Materials => materials;

    public void Report()
    {
        foreach (var (why, n) in lost.OrderByDescending(x => x.Value).Take(40)) Console.WriteLine($"  {n} x {why}");
    }

    // ---- what the game has ----

    Form? Mesh(string path)
    {
        if (meshes.TryGetValue(path, out var known)) return known;
        Form? found = null;
        try
        {
            foreach (var x in path == "" ? [] : shipped(path)?.GetExports() ?? [])
            {
                if (x is GameMesh { Levels.Length: > 0 } still) found = Still(still);
                if (x is USkeletalMesh { LODModels.Length: > 0 } moving) found = Moving(moving);
                if (found != null) break;
            }
        }
        catch (Exception e)
        {
            Lose("shape not read: " + e.GetType().Name);
        }
        if (found?.Levels.Count == 0) found = null;
        if (found == null) Lose("shape not read: " + path);
        return meshes[path] = found;
    }

    static Form Still(GameMesh mesh) => new(mesh.Levels.Select(x =>
    {
        var uv = x.VertexBuffer!.UV;
        return new Level(x.PositionVertexBuffer!.Verts, uv.Select(v => (FVector)v.Normal[^1]).ToArray(), uv.Select(v => v.UV.Length > 0 ? v.UV[0].U : 0).ToArray(), uv.Select(v => v.UV.Length > 0 ? v.UV[0].V : 0).ToArray(),
            x.IndexBuffer!.Buffer!, x.Sections.Select(s => (s.MaterialIndex, s.FirstIndex, s.NumTriangles)).ToList());
    }).ToList(), mesh.GetOrDefault("StaticMaterials", Array.Empty<FStructFallback>()).Select(x => Named(x.GetOrDefault<FPackageIndex?>("MaterialInterface"))).ToList());

    // What moves is taken as it was made, with its arms and wheels at rest.
    static Form Moving(USkeletalMesh mesh)
    {
        var levels = new List<Level>();
        var settings = mesh.GetOrDefault("LODInfo", Array.Empty<FStructFallback>());
        for (int i = 0; i < mesh.LODModels!.Length; i++)
        {
            var x = mesh.LODModels[i];
            if (x.SkipLod || x.Sections == null || x.Indices?.Buffer is not { Length: > 2 } index || x.VertexBufferGPUSkin == null) continue;
            FSkelMeshVertexBase[] corners = x.VertexBufferGPUSkin.VertsHalf.Length > 0 ? x.VertexBufferGPUSkin.VertsHalf : x.VertexBufferGPUSkin.VertsFloat;
            var other = settings.ElementAtOrDefault(i)?.GetOrDefault("LODMaterialMap", Array.Empty<int>()) ?? [];
            var sections = x.Sections.Select((s, n) => (Slot: other.ElementAtOrDefault(n) is var o && n < other.Length && o >= 0 ? o : s.MaterialIndex, First: s.BaseIndex, Triangles: s.NumTriangles, s.bDisabled)).Where(s => !s.bDisabled).Select(s => (s.Slot, s.First, s.Triangles)).ToList();
            if (corners.Length < 3 || sections.Any(s => s.First < 0 || s.First + (long)s.Triangles * 3 > index.Length) || index.Any(k => k >= corners.Length)) continue;
            levels.Add(new Level(corners.Select(c => c.Pos).ToArray(), corners.Select(c => (FVector)c.Normal[^1]).ToArray(), corners.Select(c => c.UVs.Length > 0 ? c.UVs[0].U : 0).ToArray(), corners.Select(c => c.UVs.Length > 0 ? c.UVs[0].V : 0).ToArray(), index, sections));
        }
        return new(levels, mesh.SkeletalMaterials.Select(m => Named(m.MaterialInterface)).ToList());
    }

    // What a mesh is painted with: the game says it, for what it does not know there is the project.
    List<string> Slots(string path)
    {
        var game = Mesh(path)?.Slots ?? [];
        if (game.Count > 0 && game.All(x => x != "")) return game;
        var local = Written(path);
        return Enumerable.Range(0, Math.Max(game.Count, local.Count)).Select(i => game.ElementAtOrDefault(i) is { Length: > 0 } x ? x : local.ElementAtOrDefault(i) ?? "").ToList();
    }

    List<string> Written(string path) => Asset(path)?.GetExports().FirstOrDefault(x => x.Class?.Name.ToString() == "StaticMesh")?.GetOrDefault("StaticMaterials", Array.Empty<FStructFallback>())
        .Select(x => Named(x.GetOrDefault<FPackageIndex?>("MaterialInterface"))).ToList() ?? [];

    static int Triangles(Level x) => x.Sections.Sum(s => s.Triangles);

    // The finest level that is not too expensive. The next one may be only a box around the thing, then a more expensive one is better.
    static Level? Fitting(List<Level> levels, int share)
    {
        int i = levels.FindIndex(x => Triangles(x) <= share);
        if (i < 0) return levels.LastOrDefault();
        return i > 0 && Triangles(levels[i - 1]) <= share * 5 && Triangles(levels[i]) * 6 < Triangles(levels[i - 1]) ? levels[i - 1] : levels[i];
    }

    byte[]? Make(List<Part> parts, Func<string, int> number, int near, int far)
    {
        var all = parts.Select(p => (Part: p, Mesh: Mesh(p.Mesh), Slots: Slots(p.Mesh))).Where(x => x.Mesh != null).ToList();
        if (all.Count == 0) return null;
        var data = new MemoryStream();
        var lods = new List<object>();
        float[] low = [], size = [];
        int before = int.MaxValue;
        foreach (int most in new[] { near, far })
        {
            var corners = new List<(FVector At, FVector Up, float U, float V)>();
            var groups = new SortedDictionary<int, List<int>>();
            foreach (var (part, mesh, slots) in all)
            {
                int share = Math.Max(60, most / all.Count);
                string Slot(int index) => part.Paint.ElementAtOrDefault(index) is { Length: > 0 } other ? other : slots.ElementAtOrDefault(index) ?? "";
                int Surface(int index)
                {
                    var paint = Slot(index);
                    return Regex.IsMatch(paint, "Decal|Fog|Hologram|Invisible", RegexOptions.IgnoreCase) ? -1 : number(paint);
                }
                // The last level of a tree is a picture that turns to the player, it cannot be used here.
                var levels = mesh!.Levels.Where(l => l.Sections.Any(s => s.Triangles > 0 && Surface(s.Slot) >= 0)).ToList();
                // That of a building is a box with a picture in fixed colours, any other level is better.
                if (near == Near && levels.Where(l => !l.Sections.Any(s => s.Triangles > 0 && Paint(Slot(s.Slot)).Texture.Contains("Imposter"))).ToList() is { Count: > 0 } real) levels = real;
                if (Fitting(levels, share) is not { } level) continue;
                int first = corners.Count;
                var verts = level.At;
                var s = part.At.Scale3D;
                var turned = new FVector(s.X == 0 ? 1 : 1 / s.X, s.Y == 0 ? 1 : 1 / s.Y, s.Z == 0 ? 1 : 1 / s.Z);
                for (int i = 0; i < verts.Length; i++)
                {
                    var up = part.At.Rotation.RotateVector(level.Up[i] * turned);
                    var spot = part.At.TransformPosition(verts[i]) * 0.01f;
                    spot.Z = Math.Min(spot.Z, Station);
                    corners.Add((spot, up.GetSafeNormal(), level.U[i], level.V[i]));
                }
                foreach (var section in level.Sections)
                {
                    int surface = Surface(section.Slot);
                    if (surface < 0) continue;
                    if (!groups.TryGetValue(surface, out var list)) groups[surface] = list = [];
                    for (int i = 0; i < section.Triangles * 3; i++) list.Add(first + (int)level.Index[section.First + i]);
                }
            }
            int triangles = groups.Values.Sum(x => x.Count) / 3;
            if (triangles == 0 || triangles > Most)
            {
                if (lods.Count == 0) Lose(triangles == 0 ? "nothing to see" : "too many triangles");
                break;
            }
            if (triangles >= before * 0.8) break; // it would look the same
            before = triangles;
            // Corners that no triangle uses would only be sent for nothing.
            var place = new Dictionary<int, int>();
            foreach (int i in groups.Values.SelectMany(x => x)) place.TryAdd(i, place.Count);
            var used = place.OrderBy(x => x.Value).Select(x => corners[x.Key]).ToList();
            if (low.Length == 0)
            {
                low = [used.Min(c => c.At.X), used.Min(c => c.At.Y), used.Min(c => c.At.Z)];
                size = [Math.Max(0.01f, used.Max(c => c.At.X) - low[0]), Math.Max(0.01f, used.Max(c => c.At.Y) - low[1]), Math.Max(0.01f, used.Max(c => c.At.Z) - low[2])];
            }
            var w = new BinaryWriter(data);
            long at = data.Position;
            foreach (var c in used)
            {
                float[] p = [c.At.X, c.At.Y, c.At.Z], n = [c.Up.X, c.Up.Y, c.Up.Z];
                for (int i = 0; i < 2; i++) w.Write((short)Math.Round(Math.Clamp((p[i] - low[i]) / size[i], 0, 1) * 32767));
                // the Space Elevator is so high that its parts would lose their form without the rest
                double high = Math.Clamp(((double)p[2] - low[2]) / size[2], 0, 1) * 32767, whole = Math.Floor(high);
                w.Write((short)whole);
                w.Write((short)Math.Round((high - whole) * 32767));
                for (int i = 0; i < 3; i++) w.Write((sbyte)Math.Round(Math.Clamp(float.IsFinite(n[i]) ? n[i] : 0, -1, 1) * 127));
                w.Write((sbyte)0);
                w.Write(BitConverter.HalfToUInt16Bits((Half)c.U));
                w.Write(BitConverter.HalfToUInt16Bits((Half)c.V));
            }
            long numbersAt = data.Position;
            bool wide = used.Count > 65535;
            var list2 = new List<int[]>();
            int total = 0;
            foreach (var (surface, list) in groups)
            {
                if (list.Count == 0) continue;
                list2.Add([surface, total, list.Count]);
                total += list.Count;
                foreach (int i in list)
                {
                    if (wide) w.Write((uint)place[i]);
                    else w.Write((ushort)place[i]);
                }
            }
            while (data.Position % 4 != 0) w.Write((byte)0);
            w.Flush();
            lods.Add(new { v = new[] { at, used.Count }, i = new[] { numbersAt, total, wide ? 4 : 2 }, parts = list2 });
        }
        if (lods.Count == 0) return null;
        var head = Encoding.UTF8.GetBytes(JsonSerializer.Serialize(new { low, size, lods })).ToList();
        while (head.Count % 4 != 0) head.Add((byte)' ');
        return [.. BitConverter.GetBytes(head.Count), .. head, .. data.ToArray()];
    }
}
