// Takes the shapes and surfaces of buildings out of the installed game for the 3D map of the own server.
// The modding project knows what a building consists of, where its parts are and what they are painted with. The shapes and textures
// themselves are only in the game. Like the pictures they stay on this computer and in the package for the own server.
//
// models.json: {"materials": [{t, m, k, c, r}], "classes": {"Build_X": {"f": "Build_X.bin", "way": true}}}, way: it is stretched along its length
//   t texture, m masks of it (red shade, green first paint, blue second paint), k 0 one texture, 1 layers one below another, 2 only the colour c, 3 glass, r 1 every other repetition is mirrored
// Build_X.bin: length of the head (uint32), the head as JSON {"low", "size", "lods": [{"v": [at, count], "i": [at, count, bytes of one], "parts": [[material, from, count]]}]},
//   then the numbers; a corner is x y z 0 (int16, 32767 is the whole size), nx ny nz 0 (int8), u v (half)

using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using CUE4Parse.FileProvider;
using CUE4Parse.UE4.Assets;
using CUE4Parse.UE4.Assets.Exports;
using CUE4Parse.UE4.Assets.Exports.StaticMesh;
using CUE4Parse.UE4.Assets.Objects;
using CUE4Parse.UE4.Assets.Readers;
using CUE4Parse.UE4.Objects.Core.Math;
using CUE4Parse.UE4.Objects.UObject;
using CUE4Parse.UE4.Versions;

// The game leaves descriptions of its data out, so the place where the shape begins is searched for instead. The rest of a mesh is not needed.
public class GameMesh : UObject
{
    public FStaticMeshLODResources[] Levels = [];

    public override void Deserialize(FAssetArchive Ar, long validPos)
    {
        long from = Ar.Position;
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

public record Part(string Name, string Mesh, FTransform At, List<string> Paint);
public record Skin(string Texture, string Mask, int Kind, float[] Colour, bool Old);

public class Models(Func<string, GameMesh?> shape, string content, string target, Func<string, int, byte[]?> texture, Func<string, string, bool, byte[]?> mask)
{
    const int Near = 6000, Far = 700, Most = 60000; // triangles of a building from near and from far, more than the last is not taken

    readonly DefaultFileProvider project = Project(content);
    readonly Dictionary<string, GameMesh?> meshes = [];
    readonly Dictionary<string, (List<Part>, string)> buildings = [];
    readonly Dictionary<string, Skin> skins = [];
    readonly Dictionary<string, int> numbers = [];
    readonly List<object> materials = [];
    readonly Dictionary<string, int> lost = [];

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
        foreach (var file in project.Files.Values.Where(f => Regex.IsMatch(f.Path, @"/FactoryGame/.*/Build_[^/]+\.uasset$", RegexOptions.IgnoreCase)).OrderBy(f => f.Path, StringComparer.Ordinal))
        {
            all++;
            string name = file.NameWithoutExtension;
            try
            {
                var (parts, way) = Building(Short(file.Path));
                if (way != "") parts = [new Part("way", way, new FTransform(FVector.ZeroVector), [])];
                if (parts.Count == 0)
                {
                    Lose("no parts");
                    continue;
                }
                var made = Make(parts, way != "");
                if (made == null) continue;
                File.WriteAllBytes(Path.Combine(target, name + ".bin"), made);
                classes[name] = way != "" ? new { f = name + ".bin", way = true } : new { f = name + ".bin" };
            }
            catch (Exception e) // one building less is no reason to lose the others
            {
                Lose(e.GetType().Name + ": " + e.Message.ReplaceLineEndings(" "));
            }
        }
        foreach (var (why, n) in lost.OrderByDescending(x => x.Value).Take(25)) Console.WriteLine($"  {n} x {why}");
        Console.WriteLine($"{classes.Count} models of {all} buildings, {materials.Count} surfaces");
        if (classes.Count == 0) return 1;
        File.WriteAllText(Path.Combine(target, "models.json"), JsonSerializer.Serialize(new { materials, classes }));
        return 0;
    }

    void Lose(string why) => lost[why] = lost.GetValueOrDefault(why) + 1;

    // ---- what the project says ----

    // "/Game/FactoryGame/A/B.B", "Content/FactoryGame/A/B.uasset" and "FactoryGame/Content/FactoryGame/A/B" are all A/B.
    static string Short(string? path)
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

    static string Named(FPackageIndex? x) => x is { IsNull: false } ? Short(x.ResolvedObject?.GetPathName()) : "";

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
        if (Named(plain.GetOrDefault<FPackageIndex?>("mMesh")) is { Length: > 0 } along) way = along;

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
            var mesh = Named(x.GetOrDefault<FPackageIndex?>("StaticMesh"));
            var old = parts.FirstOrDefault(p => p.Name == x.Name);
            if (x.Class?.Name.ToString() is null or "StaticMesh" || mesh == "" && old == null) continue;
            if (!x.GetOrDefault("bVisible", true) || x.GetOrDefault("bHiddenInGame", false) || Regex.IsMatch(x.Name + " " + mesh, "Fog|Hologram|BuildEffect|Preview|Highlight|Clearance|Arrow|Imposter|Collision|/Cube$|/Plane$", RegexOptions.IgnoreCase))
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
        return buildings[path] = (parts, way);
    }

    // The paint of a material: what it does not say itself, the material that it was made from says.
    Skin Paint(string path)
    {
        if (skins.TryGetValue(path, out var known)) return known;
        var textures = new Dictionary<string, string>();
        var colours = new Dictionary<string, FLinearColor>();
        var switches = new Dictionary<string, bool>();
        string at = path, last = path;
        for (int i = 0; i < 12 && Asset(at)?.GetExports().FirstOrDefault(x => x.Class?.Name.ToString() is "Material" or "MaterialInstanceConstant") is { } m; i++)
        {
            last = at;
            static string Of(FStructFallback x) => x.GetOrDefault<FStructFallback?>("ParameterInfo")?.GetOrDefault<FName>("Name").Text ?? "";
            foreach (var x in m.GetOrDefault("TextureParameterValues", Array.Empty<FStructFallback>())) textures.TryAdd(Of(x), Named(x.GetOrDefault<FPackageIndex?>("ParameterValue")));
            foreach (var x in m.GetOrDefault("VectorParameterValues", Array.Empty<FStructFallback>())) colours.TryAdd(Of(x), x.GetOrDefault<FLinearColor>("ParameterValue"));
            foreach (var x in m.GetOrDefault<FStructFallback?>("StaticParametersRuntime")?.GetOrDefault("StaticSwitchParameters", Array.Empty<FStructFallback>()) ?? []) switches.TryAdd(Of(x), x.GetOrDefault<bool>("Value"));
            foreach (var x in m.Owner!.GetExports().Where(x => x.Class?.Name.ToString().StartsWith("MaterialExpressionTextureSample") == true))
            {
                if (Named(x.GetOrDefault<FPackageIndex?>("Texture")) is { Length: > 0 } t) textures.TryAdd(x.GetOrDefault<FName>("ParameterName").Text is { Length: > 0 } n && n != "None" ? n : "sample " + t, t);
            }
            at = Named(m.GetOrDefault<FPackageIndex?>("Parent"));
        }
        string Find(string parameter, string file) => textures.Where(x => Regex.IsMatch(x.Key, parameter, RegexOptions.IgnoreCase) && x.Value != "").Select(x => x.Value).FirstOrDefault()
            ?? textures.Values.FirstOrDefault(x => x.StartsWith("Buildable/") && Regex.IsMatch(x, file, RegexOptions.IgnoreCase)) ?? "";
        string colour = Find("^(Albedo|Base ?Colou?r|Diffuse|BC)", "_(BC|Alb|Albedo|D|BaseColor)$"), masks = Find("^(AO ?Masks?|Mask ?AO)$", "_AOMasks?$");
        var tint = colours.Where(x => Regex.IsMatch(x.Key, "colou?r|tint", RegexOptions.IgnoreCase) && !Regex.IsMatch(x.Key, "emis|light|glow", RegexOptions.IgnoreCase)).Select(x => (FLinearColor?)x.Value).FirstOrDefault() ?? new FLinearColor(0.25f, 0.27f, 0.3f, 1);
        var rgb = new[] { tint.R, tint.G, tint.B }.Select(x => (float)Math.Round(Math.Pow(Math.Clamp(x, 0, 1), 1 / 2.2), 3)).ToArray();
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
        if (skin.Kind < 2 && t == "") Lose("surface without a texture: " + path);
        string m = t == "" || skin.Mask == "" ? "" : Save(skin.Mask, "_m", mask(skin.Mask, skin.Texture, skin.Old));
        materials.Add(new { t, m, k = t == "" && skin.Kind < 2 ? 2 : skin.Kind, c = skin.Colour, r = mirrored ? 1 : 0 });
        return numbers[key] = numbers.Count;
    }

    // ---- what the game has ----

    GameMesh? Mesh(string path)
    {
        if (meshes.TryGetValue(path, out var known)) return known;
        var found = shape(path);
        if (found == null) Lose("shape not read: " + path);
        return meshes[path] = found;
    }

    List<string> Slots(string path) => Asset(path)?.GetExports().FirstOrDefault(x => x.Class?.Name.ToString() == "StaticMesh")?.GetOrDefault("StaticMaterials", Array.Empty<FStructFallback>())
        .Select(x => Named(x.GetOrDefault<FPackageIndex?>("MaterialInterface"))).ToList() ?? [];

    static int Triangles(FStaticMeshLODResources x) => x.Sections.Sum(s => s.NumTriangles);

    byte[]? Make(List<Part> parts, bool way)
    {
        var all = parts.Select(p => (Part: p, Mesh: Mesh(p.Mesh), Slots: Slots(p.Mesh))).Where(x => x.Mesh != null).ToList();
        if (all.Count == 0) return null;
        var data = new MemoryStream();
        var lods = new List<object>();
        float[] low = [], size = [];
        int before = int.MaxValue;
        foreach (int most in new[] { Near, Far })
        {
            var corners = new List<(FVector At, FVector Up, float U, float V)>();
            var groups = new SortedDictionary<int, List<int>>();
            foreach (var (part, mesh, slots) in all)
            {
                int share = Math.Max(60, most / all.Count);
                var level = mesh!.Levels.FirstOrDefault(x => Triangles(x) <= share) ?? mesh.Levels[^1];
                int first = corners.Count;
                var verts = level.PositionVertexBuffer!.Verts;
                var s = part.At.Scale3D;
                var turned = new FVector(s.X == 0 ? 1 : 1 / s.X, s.Y == 0 ? 1 : 1 / s.Y, s.Z == 0 ? 1 : 1 / s.Z);
                for (int i = 0; i < verts.Length; i++)
                {
                    var item = level.VertexBuffer!.UV[i];
                    var up = part.At.Rotation.RotateVector((FVector)item.Normal[^1] * turned);
                    corners.Add((part.At.TransformPosition(verts[i]) * 0.01f, up.GetSafeNormal(), item.UV.Length > 0 ? item.UV[0].U : 0, item.UV.Length > 0 ? item.UV[0].V : 0));
                }
                foreach (var section in level.Sections)
                {
                    var paint = part.Paint.ElementAtOrDefault(section.MaterialIndex) is { Length: > 0 } other ? other : slots.ElementAtOrDefault(section.MaterialIndex) ?? "";
                    if (Regex.IsMatch(paint, "Decal|Fog|Hologram|Invisible", RegexOptions.IgnoreCase)) continue;
                    int number = Number(paint);
                    if (!groups.TryGetValue(number, out var list)) groups[number] = list = [];
                    for (int i = 0; i < section.NumTriangles * 3; i++) list.Add(first + (int)level.IndexBuffer!.Buffer![section.FirstIndex + i]);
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
                for (int i = 0; i < 3; i++) w.Write((short)Math.Round(Math.Clamp((p[i] - low[i]) / size[i], 0, 1) * 32767));
                w.Write((short)0);
                for (int i = 0; i < 3; i++) w.Write((sbyte)Math.Round(Math.Clamp(float.IsFinite(n[i]) ? n[i] : 0, -1, 1) * 127));
                w.Write((sbyte)0);
                w.Write(BitConverter.HalfToUInt16Bits((Half)c.U));
                w.Write(BitConverter.HalfToUInt16Bits((Half)c.V));
            }
            long numbersAt = data.Position;
            bool wide = used.Count > 65535;
            var list2 = new List<int[]>();
            int total = 0;
            foreach (var (number, list) in groups)
            {
                if (list.Count == 0) continue;
                list2.Add([number, total, list.Count]);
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
