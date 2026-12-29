// Takes the landscape out of the installed game for the 3D map of the own server: the ground with its kinds of soil, rocks, arches, caves,
// trees and water, all of it where it is in the game. Like the shapes of buildings it stays on this computer and in the package for the own server.
//
// land.json: {"x", "y", "step", "side", "low", "unit": the ground, "waters", "ground", "layers", "means": colours of the kinds of soil,
//   "materials": as in models.json, "shapes": [{"f", "r": radius in metres, "k": rock, tree or thing, "at": the first one, "n": how many}]}
// height.bin: side * side heights (uint16, 0 = nothing there, else low + (n - 1) * unit metres), each written as the difference from its left
//   neighbour, first all lower bytes, then all higher ones
// water.bin: 1920 * 1920 levels of water every 4 m from -3328, -3840 (int16, tenths of a metre, -32768 = none), written in the same way
// ground.png: its colour, alpha is 255 - the number of the prevailing kind of soil; layers.png: these kinds one below another
// things.bin: what stands there, sorted by shapes and squares of 128 m; x y z (float), turning (4 * int16), size (3 * half), 0 (int16)

using System.Text.Json;
using System.Text.RegularExpressions;
using CUE4Parse.FileProvider;
using CUE4Parse.UE4.Assets;
using CUE4Parse.UE4.Assets.Exports;
using CUE4Parse.UE4.Assets.Exports.Component.Landscape;
using CUE4Parse.UE4.Assets.Exports.Component.StaticMesh;
using CUE4Parse.UE4.Assets.Exports.Texture;
using CUE4Parse.UE4.Objects.Core.Math;
using CUE4Parse.UE4.Objects.PhysicsEngine;
using CUE4Parse.UE4.Objects.UObject;
using CUE4Parse_Conversion.Textures;

public class Land(DefaultFileProvider provider, Models models, string target, Func<string, CTexture?> texture, Func<int, int, int, byte[], byte[]> png)
{
    const int WaterSide = 1920, WaterStep = 4, WaterX = -3328, WaterY = -3840, None = short.MinValue;
    const int Square = 128;

    // Names of the kinds of soil and textures that belong to them, the first that fits is used.
    static readonly (string Name, string Texture)[] Soils =
    [
        ("RedJungle", "RedJungle/TX_Grass_RedJungle_01_Alb"), ("GrassRed|RedGrass", "GrassRed/TX_GrassRed_01_Alb"), ("Forest", "Forest/TX_Forest_01_Alb"),
        ("Grass", "Grass/TX_Grass_01_Alb"), ("Gravel|Stone", "Stones/Gravel_Alb"), ("Pebb", "Pebbels/TX_SandPebbles_01_Alb"), ("Crack|Dry", "Sand/Sand_Dry_02_Alb"),
        ("SandRock", "SandRock/TX_SandRock_Alb_01"), ("Ripple", "Sand/TX_SandRipples_BC"), ("Sand", "Sand/TX_Sand_BC"), ("Coral|SeaRock", "SeaRocks/TX_SeaRocks_01_Alb"),
        ("Puddle", "Soil/TX_Puddles_01_Alb"), ("Soil|Mud|Dirt|Road", "Soil/TX_Soil_01_Alb"), ("Moss", "Moss/GreenMoss_Alb"), ("Cliff|Rock", "Cliff/Cliff_Detail_Alb"),
    ];

    record Piece(int X, int Y, int Side, ushort[] Heights, bool[]? Holes, byte[] Kind, uint[] Colour, double Scale, double Up, double Raise);
    record struct Thing(int Shape, float X, float Y, float Z, FQuat Turn, FVector Size);
    record Pool(FVector[] Corners, double Level, bool Sure);

    readonly List<Piece> pieces = [];
    readonly List<Thing> things = [];
    readonly List<Pool> pools = [];
    readonly Dictionary<string, UObject?> patterns = [];
    readonly Dictionary<string, int> shapes = [];
    readonly List<(string Mesh, List<string> Paint, bool Grows)> shapeList = [];
    readonly Dictionary<string, int> notes = [];
    readonly Dictionary<string, int> soilNames = [];
    readonly float[][] means = new float[Soils.Length][];
    readonly HashSet<int> usedSoils = [];

    void Note(string what) => notes[what] = notes.GetValueOrDefault(what) + 1;

    public int Take()
    {
        ObjectTypeRegistry.RegisterClass("FGFoliageInstancedSMC", typeof(UFoliageInstancedStaticMeshComponent));
        Directory.CreateDirectory(target);
        var layers = new List<CTexture?>();
        for (int i = 0; i < Soils.Length; i++)
        {
            layers.Add(texture("World/Environment/Landscape/Texture/Tiles/" + Soils[i].Texture));
            means[i] = Mean(layers[i]);
        }
        var maps = provider.Files.Keys.Where(x => Regex.IsMatch(x, @"/Map/GameLevel01/.*\.umap$", RegexOptions.IgnoreCase)).OrderBy(x => x, StringComparer.Ordinal).ToList();
        int done = 0;
        foreach (var path in maps)
        {
            try
            {
                if (provider.LoadPackage(path) is IoPackage package) Level(package);
            }
            catch (Exception e)
            {
                Note($"part of the map not read: {e.GetType().Name}: {First(e)}");
            }
            if (++done % 200 == 0) Console.WriteLine($"{done} of {maps.Count} parts of the map: {pieces.Count} pieces of ground, {things.Count} things, {pools.Count} waters");
        }
        Console.WriteLine($"{maps.Count} parts of the map: {pieces.Count} pieces of ground, {things.Count} things, {pools.Count} waters");
        foreach (var (name, n) in soilNames.OrderByDescending(x => x.Value)) Console.WriteLine($"  soil {name}: {n}");
        object? ground = null;
        try
        {
            if (pieces.Count > 0) ground = Ground(layers);
        }
        catch (Exception e)
        {
            Console.WriteLine($"the ground: {e}");
        }
        var list = Things();
        foreach (var (what, n) in notes.OrderByDescending(x => x.Value).Take(60)) Console.WriteLine($"  {n} x {what}");
        models.Report();
        if (ground == null) return 1;
        File.WriteAllText(Path.Combine(target, "land.json"), JsonSerializer.Serialize(new { ground, materials = models.Materials, shapes = list }));
        return 0;
    }

    static string First(Exception e) => e.Message.ReplaceLineEndings(" ")[..Math.Min(160, e.Message.ReplaceLineEndings(" ").Length)];

    // ---- one part of the map ----

    void Level(IoPackage package)
    {
        for (int i = 0; i < package.ExportMap.Length; i++)
        {
            string name = package.ResolveObjectIndex(package.ExportMap[i].ClassIndex)?.Name.Text ?? "";
            bool ground = name == "LandscapeComponent", water = name == "FGWaterVolume";
            bool mesh = Regex.IsMatch(name, "(StaticMeshComponent|InstancedSMC|MeshProxy)$") && !name.StartsWith("HLOD") && !name.StartsWith("Landscape");
            if (name == "SplineMeshComponent") Note("bent meshes are left out");
            if (!ground && !water && !mesh) continue;
            try
            {
                if (package.ExportsLazy[i].Value is not { } x) continue;
                if (ground) Soil(x);
                else if (water) Water(x);
                else Mesh(x);
            }
            catch (Exception e)
            {
                Note($"{name}: {e.GetType().Name}: {First(e)}");
            }
        }
    }

    // A thing in the world only tells what is different from its pattern.
    UObject? Pattern(UObject x)
    {
        if (x.Template is not { } t) return null;
        string key = t.GetPathName();
        if (patterns.TryGetValue(key, out var known)) return known;
        UObject? found = null;
        try
        {
            found = t.Load();
        }
        catch (Exception e)
        {
            Note($"pattern not read: {First(e)}");
        }
        return patterns[key] = found;
    }

    T Of<T>(UObject x, string name, T other)
    {
        UObject? at = x;
        for (int i = 0; at != null && i < 8; i++, at = Pattern(at))
        {
            if (at.Properties.Any(p => p.Name.Text == name)) return at.GetOrDefault(name, other);
        }
        return other;
    }

    FTransform Place(UObject x)
    {
        var at = One(x);
        UObject? o = x;
        for (int i = 0; i < 16; i++)
        {
            var above = o!.GetOrDefault<FPackageIndex?>("AttachParent");
            if (above is null || above.IsNull || (o = above.Load()) == null) break;
            at *= One(o);
        }
        return at;
    }

    FTransform One(UObject x) => new(Of(x, "RelativeRotation", FRotator.ZeroRotator), Of(x, "RelativeLocation", FVector.ZeroVector), Of(x, "RelativeScale3D", FVector.OneVector));

    // ---- the ground ----

    void Soil(UObject x)
    {
        int quads = x.GetOrDefault("ComponentSizeQuads", 0), inner = x.GetOrDefault("SubsectionSizeQuads", 0), parts = Math.Max(1, x.GetOrDefault("NumSubsections", 1));
        if (quads < 1 || inner < 1) { Note("ground without a size"); return; }
        var at = Place(x);
        if (pieces.Count == 0) Console.WriteLine($"the first piece of ground: {quads} quads, {parts} * {inner}, place {at.Translation}, size {at.Scale3D}");
        if (Pixels(x.GetOrDefault<UTexture2D?>("HeightmapTexture")) is not { } map) { Note("ground without heights"); return; }
        var bias = x.GetOrDefault("HeightmapScaleBias", new FVector4(0, 0, 0, 0));
        int side = quads + 1;
        var heights = new ushort[side * side];
        Each(side, inner, parts, bias, map.Width, map.Height, (to, from) => heights[to] = (ushort)(map.Data[from * 4] << 8 | map.Data[from * 4 + 1]));
        // Which kinds of soil are there, and how much of each.
        var kind = new byte[side * side];
        var best = new int[side * side];
        var sum = new float[side * side * 4];
        bool[]? holes = null;
        var textures = x.GetOrDefault("WeightmapTextures", Array.Empty<FPackageIndex>()).Select(t => new Lazy<(int Width, int Height, byte[] Data)?>(() => Pixels(t.Load<UTexture2D>()))).ToArray();
        var over = x.GetOrDefault("WeightmapScaleBias", new FVector4(0, 0, 0, 0));
        foreach (var layer in x.GetOrDefault("WeightmapLayerAllocations", Array.Empty<CUE4Parse.UE4.Assets.Objects.FStructFallback>()))
        {
            var info = layer.GetOrDefault<FPackageIndex?>("LayerInfo");
            string name = info is { IsNull: false } ? info.Name : "";
            soilNames[name] = soilNames.GetValueOrDefault(name) + 1;
            int texture = layer.GetOrDefault<byte>("WeightmapTextureIndex"), channel = layer.GetOrDefault<byte>("WeightmapTextureChannel");
            if (texture >= textures.Length || channel > 3 || textures[texture].Value is not { } weights) { Note("soil without its picture"); continue; }
            if (Regex.IsMatch(name, "Visib|Hole", RegexOptions.IgnoreCase))
            {
                holes = new bool[side * side];
                Each(side, inner, parts, over, weights.Width, weights.Height, (to, from) => holes[to] = weights.Data[from * 4 + channel] > 170);
                continue;
            }
            int soil = Array.FindIndex(Soils, s => Regex.IsMatch(name, s.Name, RegexOptions.IgnoreCase));
            if (soil < 0) soil = 3;
            usedSoils.Add(soil);
            var mean = means[soil];
            Each(side, inner, parts, over, weights.Width, weights.Height, (to, from) =>
            {
                int w = weights.Data[from * 4 + channel];
                if (w == 0) return;
                for (int c = 0; c < 3; c++) sum[to * 4 + c] += mean[c] * w;
                sum[to * 4 + 3] += w;
                if (w > best[to]) (best[to], kind[to]) = (w, (byte)soil);
            });
        }
        var colour = new uint[side * side];
        for (int i = 0; i < colour.Length; i++)
        {
            float w = sum[i * 4 + 3];
            if (w == 0) kind[i] = 3;
            for (int c = 0; c < 3; c++) colour[i] |= (uint)Math.Clamp(w > 0 ? sum[i * 4 + c] / w : means[3][c], 0, 255) << c * 8;
        }
        double scale = Math.Abs(at.Scale3D.X) * 0.01;
        if (scale < 0.05 || Math.Abs(at.Rotation.Rotator().Yaw) > 0.1f) { Note($"ground turned or too small: {at}"); return; }
        pieces.Add(new Piece((int)Math.Round(at.Translation.X * 0.01 / scale), (int)Math.Round(at.Translation.Y * 0.01 / scale), side, heights, holes, kind, colour, scale, at.Scale3D.Z * 0.01 / 128, at.Translation.Z * 0.01));
    }

    // Where in a texture the values for each corner of a piece are. Its parts have their common rims twice.
    static void Each(int side, int inner, int parts, FVector4 bias, int width, int height, Action<int, int> use)
    {
        int left = (int)Math.Round(bias.Z * width - 0.5), up = (int)Math.Round(bias.W * height - 0.5);
        if (left < 0 || left + parts * (inner + 1) > width) left = Math.Clamp((int)(bias.Z * width), 0, Math.Max(0, width - parts * (inner + 1)));
        if (up < 0 || up + parts * (inner + 1) > height) up = Math.Clamp((int)(bias.W * height), 0, Math.Max(0, height - parts * (inner + 1)));
        for (int y = 0; y < side; y++)
        {
            int v = Math.Min(y / inner, parts - 1), row = Math.Min(height - 1, up + v * (inner + 1) + y - v * inner);
            for (int x = 0; x < side; x++)
            {
                int u = Math.Min(x / inner, parts - 1);
                use(y * side + x, row * width + Math.Min(width - 1, left + u * (inner + 1) + x - u * inner));
            }
        }
    }

    // The finest picture as red, green, blue and alpha. Numbers may not be changed in it, so it is not decoded when it does not have to be.
    (int Width, int Height, byte[] Data)? Pixels(UTexture2D? t)
    {
        if (t == null) return null;
        int first = t.GetFirstMipIndex();
        if (first < 0 || t.GetMip(first) is not { } mip) { Note($"no data in a texture of the ground, {t.Format}"); return null; }
        byte[] data;
        int width = mip.SizeX, height = mip.SizeY;
        if (t.Format == EPixelFormat.PF_B8G8R8A8 && mip.BulkData!.Data is { } raw && raw.Length >= width * height * 4)
        {
            data = new byte[width * height * 4];
            for (int i = 0; i < data.Length; i += 4) (data[i], data[i + 1], data[i + 2], data[i + 3]) = (raw[i + 2], raw[i + 1], raw[i], raw[i + 3]);
            return (width, height, data);
        }
        if (t.Decode(new CUE4Parse_Conversion.Options.ExportOptions()) is not { } p || p.PixelFormat is not (EPixelFormat.PF_B8G8R8A8 or EPixelFormat.PF_R8G8B8A8)) { Note($"a texture of the ground is {t.Format}"); return null; }
        data = p.Data.ToArray();
        if (p.PixelFormat == EPixelFormat.PF_B8G8R8A8) for (int i = 0; i < data.Length; i += 4) (data[i], data[i + 2]) = (data[i + 2], data[i]);
        return (p.Width, p.Height, data);
    }

    static float[] Mean(CTexture? t)
    {
        if (t == null) return [110, 105, 80];
        var sum = new double[3];
        for (int i = 0; i < t.Width * t.Height; i++) for (int c = 0; c < 3; c++) sum[c] += t.Data[i * 4 + c];
        return sum.Select(x => (float)(x / (t.Width * t.Height))).ToArray();
    }

    object Ground(List<CTexture?> layers)
    {
        double scale = pieces.GroupBy(p => Math.Round(p.Scale, 4)).OrderByDescending(g => g.Count()).First().Key;
        int odd = pieces.RemoveAll(p => Math.Abs(p.Scale - scale) > scale * 0.01);
        int x0 = pieces.Min(p => p.X), y0 = pieces.Min(p => p.Y), all = Math.Max(pieces.Max(p => p.X + p.Side) - x0, pieces.Max(p => p.Y + p.Side) - y0), k = 1;
        while (scale * k < 1.9 || all / k + 1 > 4096) k++;
        int side = (all / k + 64) / 64 * 64;
        while (side > 4096) side -= 64;
        double low = pieces.Min(p => p.Raise + (p.Heights.Min() - 32768) * p.Up), high = pieces.Max(p => p.Raise + (p.Heights.Max() - 32768) * p.Up), unit = Math.Max(0.01, (high - low) / 65000);
        Console.WriteLine($"the ground: {pieces.Count} pieces ({odd} others), one point is {scale} m, every {k}. is taken, side {side}, from {x0 * scale}, {y0 * scale}, heights {low:0} to {high:0} m");
        var height = new ushort[side * side];
        var colour = new byte[side * side * 4];
        var used = usedSoils.Order().ToList();
        if (used.Count == 0) used.Add(3);
        int gone = 0;
        foreach (var p in pieces)
        {
            for (int y = 0; y < p.Side; y++)
            {
                int v = p.Y - y0 + y;
                if (v % k != 0 || v / k >= side) continue;
                for (int x = 0; x < p.Side; x++)
                {
                    int u = p.X - x0 + x;
                    if (u % k != 0 || u / k >= side) continue;
                    int from = y * p.Side + x, to = v / k * side + u / k;
                    for (int c = 0; c < 3; c++) colour[to * 4 + c] = (byte)(p.Colour[from] >> c * 8 & 0xFC | 2); // the last bits would only make the file large
                    colour[to * 4 + 3] = (byte)(255 - Math.Max(0, used.IndexOf(p.Kind[from])));
                    if (p.Holes?[from] == true) { gone++; height[to] = 0; continue; }
                    height[to] = (ushort)Math.Clamp(Math.Round((p.Raise + (p.Heights[from] - 32768) * p.Up - low) / unit) + 1, 1, 65535);
                }
            }
        }
        Console.WriteLine($"{height.Count(h => h > 0)} heights, {gone} in holes");
        File.WriteAllBytes(Path.Combine(target, "height.bin"), Differences(height, side));
        File.WriteAllBytes(Path.Combine(target, "ground.png"), png(side, side, 4, colour));
        const int tile = 256;
        var stack = new byte[tile * tile * 3 * used.Count];
        for (int n = 0; n < used.Count; n++)
        {
            for (int i = 0; i < tile * tile; i++)
            {
                for (int c = 0; c < 3; c++) stack[(n * tile * tile + i) * 3 + c] = layers[used[n]] is { } l ? l.Data[(i / tile * l.Height / tile * l.Width + i % tile * l.Width / tile) * 4 + c] : (byte)means[used[n]][c];
            }
        }
        File.WriteAllBytes(Path.Combine(target, "layers.png"), png(tile, tile * used.Count, 3, stack));
        double At(double x, double y)
        {
            int u = (int)Math.Round((x - x0 * scale) / scale / k), v = (int)Math.Round((y - y0 * scale) / scale / k);
            return u < 0 || v < 0 || u >= side || v >= side || height[v * side + u] == 0 ? double.NaN : low + (height[v * side + u] - 1) * unit;
        }
        Waters(At);
        return new { x = x0 * scale, y = y0 * scale, step = scale * k, side, low, unit, means = used.Select(u => means[u].Select(c => Math.Round(c / 255, 3))), soils = used.Select(u => Soils[u].Name.Split('|')[0]) };
    }

    static byte[] Differences(ushort[] all, int side)
    {
        var b = new byte[all.Length * 2];
        for (int i = 0; i < all.Length; i++)
        {
            ushort d = (ushort)(all[i] - (i % side == 0 ? 0 : all[i - 1]));
            b[i] = (byte)d;
            b[all.Length + i] = (byte)(d >> 8);
        }
        return b;
    }

    // ---- water ----

    void Water(UObject x)
    {
        var brush = Of<FPackageIndex?>(x, "BrushComponent", null) ?? Of<FPackageIndex?>(x, "RootComponent", null);
        if (brush?.Load() is not { } shape) { Note("water without a shape"); return; }
        var at = Place(shape);
        var found = false;
        foreach (var part in Of<FPackageIndex?>(shape, "BrushBodySetup", null)?.Load()?.GetOrDefault<FKAggregateGeom?>("AggGeom")?.ConvexElems ?? [])
        {
            var corners = part.VertexData.Select(v => at.TransformPosition(v) * 0.01f).ToArray();
            if (corners.Length < 4) continue;
            pools.Add(new Pool(corners, corners.Max(c => c.Z), true));
            found = true;
        }
        if (!found) Note("water without corners");
    }

    // The convex outline of a pool as seen from above.
    static List<(double X, double Y)> Outline(FVector[] corners)
    {
        var all = corners.Select(c => ((double)c.X, (double)c.Y)).Distinct().Order().ToList();
        List<(double X, double Y)> Half(IEnumerable<(double X, double Y)> points)
        {
            var h = new List<(double X, double Y)>();
            foreach (var p in points)
            {
                while (h.Count > 1 && (h[^1].X - h[^2].X) * (p.Y - h[^2].Y) - (h[^1].Y - h[^2].Y) * (p.X - h[^2].X) <= 0) h.RemoveAt(h.Count - 1);
                h.Add(p);
            }
            h.RemoveAt(h.Count - 1);
            return h;
        }
        return all.Count < 3 ? [] : [.. Half(all), .. Half(Enumerable.Reverse(all))];
    }

    void Waters(Func<double, double, double> ground)
    {
        var level = new double[WaterSide * WaterSide];
        Array.Fill(level, double.NaN);
        foreach (var pool in pools)
        {
            var line = Outline(pool.Corners);
            if (line.Count < 3) continue;
            int u0 = Math.Max(0, (int)Math.Ceiling((line.Min(p => p.X) - WaterX) / WaterStep)), u1 = Math.Min(WaterSide - 1, (int)Math.Floor((line.Max(p => p.X) - WaterX) / WaterStep));
            int v0 = Math.Max(0, (int)Math.Ceiling((line.Min(p => p.Y) - WaterY) / WaterStep)), v1 = Math.Min(WaterSide - 1, (int)Math.Floor((line.Max(p => p.Y) - WaterY) / WaterStep));
            for (int v = v0; v <= v1; v++)
            {
                for (int u = u0; u <= u1; u++)
                {
                    double x = WaterX + u * WaterStep, y = WaterY + v * WaterStep, land = ground(x, y);
                    // A flat picture of water also lies over dry valleys, it is only believed where there is no ground.
                    if (pool.Sure ? land > pool.Level + 4 : !double.IsNaN(land)) continue;
                    bool inside = true;
                    for (int i = 0; i < line.Count && inside; i++)
                    {
                        var (a, b) = (line[i], line[(i + 1) % line.Count]);
                        inside = (b.X - a.X) * (y - a.Y) - (b.Y - a.Y) * (x - a.X) >= 0;
                    }
                    if (inside && !(level[v * WaterSide + u] > pool.Level)) level[v * WaterSide + u] = pool.Level;
                }
            }
        }
        Console.WriteLine($"water: {pools.Count(p => p.Sure)} volumes and {pools.Count(p => !p.Sure)} flat pictures, {level.Count(l => !double.IsNaN(l))} points");
        File.WriteAllBytes(Path.Combine(target, "water.bin"), Differences(level.Select(l => unchecked((ushort)(short)(double.IsNaN(l) ? None : Math.Clamp(Math.Round(l * 10), -32000, 32000)))).ToArray(), WaterSide));
    }

    // ---- what stands in the world ----

    void Mesh(UObject x)
    {
        string owner = x.Outer?.Class?.Name.ToString() ?? "";
        if (owner.Contains("HLOD")) return;
        string mesh = Models.Named(Of<FPackageIndex?>(x, "StaticMesh", null));
        if (mesh == "") { Note("a thing without a shape of its own: " + owner); return; }
        if (!Of(x, "bVisible", true) || Of(x, "bHiddenInGame", false)) return;
        bool grows = mesh.Contains("/Foliage/") || mesh.Contains("/Tropical_Forest/") || mesh.Contains("/Swamp/") || mesh.Contains("Vegetation/") || mesh.Contains("/Bush/");
        bool wet = Regex.IsMatch(mesh + " " + owner, "Water|Ocean|River|Lake") && !Regex.IsMatch(mesh + " " + owner, "fall|Pump|Build", RegexOptions.IgnoreCase);
        if (!wet && Regex.IsMatch(mesh, @"Fog|/Sky/|LightShaft|Light_\d|Decal|Volume|Collision|Cloud|/Weather/|/Space/|Prototype/|/Cube|/Plane|/Sphere|Arrow|/Grass/|Emissive|/Audio|BackgroundMountains", RegexOptions.IgnoreCase)) return;
        float radius = models.Radius(mesh);
        if (radius == 0) { Note("shape not read: " + mesh); return; }
        var at = Place(x);
        if (wet)
        {
            if (radius < 3) return;
            var (low, high) = models.Box(mesh);
            FVector[] corners = [new(low.X, low.Y, high.Z), new(high.X, low.Y, high.Z), new(high.X, high.Y, high.Z), new(low.X, high.Y, high.Z)];
            corners = corners.Select(c => at.TransformPosition(c) * 0.01f).ToArray();
            if (corners.Max(c => c.Z) - corners.Min(c => c.Z) < 5) pools.Add(new Pool(corners, corners.Average(c => c.Z), false));
            return;
        }
        float least = grows ? 2.2f : 1.2f;
        var paint = Of(x, "OverrideMaterials", Array.Empty<FPackageIndex>()).Select(Models.Named).ToList();
        if (paint.All(p => p == "")) paint = [];
        int shape = -1;
        void Add(FTransform t)
        {
            var s = t.Scale3D;
            float most = Math.Max(Math.Abs(s.X), Math.Max(Math.Abs(s.Y), Math.Abs(s.Z)));
            if (!(radius * most >= least) || !float.IsFinite(t.Translation.X + t.Translation.Y + t.Translation.Z) || most > 1000) return;
            if (shape < 0)
            {
                string key = mesh + "|" + string.Join("|", paint);
                if (!shapes.TryGetValue(key, out shape))
                {
                    shapes[key] = shape = shapeList.Count;
                    shapeList.Add((mesh, paint, grows));
                }
            }
            things.Add(new Thing(shape, t.Translation.X * 0.01f, t.Translation.Y * 0.01f, t.Translation.Z * 0.01f, t.Rotation, s));
        }
        if (x is UInstancedStaticMeshComponent many)
        {
            var list = many.PerInstanceSMData ?? [];
            if (list.Length == 0) Note("empty: " + (grows ? "plants" : "things"));
            foreach (var one in list) Add(one.TransformData * at);
        }
        else
        {
            Add(at);
        }
    }

    List<object> Things()
    {
        // The same thing can be in more parts of the map.
        var all = things.DistinctBy(t => (t.Shape, (int)(t.X * 20), (int)(t.Y * 20), (int)(t.Z * 20))).ToList();
        Console.WriteLine($"{all.Count} different things of {things.Count}");
        const int most = 700000;
        for (float least = 2.5f; all.Count > most && least < 30; least *= 1.2f)
        {
            all.RemoveAll(t => shapeList[t.Shape].Grows && models.Radius(shapeList[t.Shape].Mesh) * Math.Abs(t.Size.Z) < least);
            Console.WriteLine($"  plants larger than {least * 2:0.#} m: {all.Count} things");
        }
        var list = new List<object>();
        using var file = new BinaryWriter(File.Create(Path.Combine(target, "things.bin")));
        int at = 0;
        foreach (var group in all.GroupBy(t => t.Shape).OrderByDescending(g => g.Count()))
        {
            var (mesh, paint, grows) = shapeList[group.Key];
            string name = $"s{list.Count}_{Regex.Replace(mesh[(mesh.LastIndexOf('/') + 1)..], @"[^A-Za-z0-9_\-]", "_")}.bin";
            bool made = false;
            try
            {
                made = models.Single(mesh, paint, name);
            }
            catch (Exception e)
            {
                Note($"{mesh}: {e.GetType().Name}: {First(e)}");
            }
            if (!made) continue;
            int n = 0;
            foreach (var t in group.OrderBy(t => (int)Math.Floor(t.Y / Square)).ThenBy(t => (int)Math.Floor(t.X / Square)))
            {
                file.Write(t.X);
                file.Write(t.Y);
                file.Write(t.Z);
                foreach (float q in new[] { t.Turn.X, t.Turn.Y, t.Turn.Z, t.Turn.W }) file.Write((short)Math.Round(Math.Clamp(float.IsFinite(q) ? q : 0, -1, 1) * 32767));
                foreach (float s in new[] { t.Size.X, t.Size.Y, t.Size.Z }) file.Write(BitConverter.HalfToUInt16Bits((Half)s));
                file.Write((short)0);
                n++;
            }
            list.Add(new { f = name, r = Math.Round(models.Radius(mesh), 2), k = grows ? "tree" : Regex.IsMatch(mesh, "/Rock/|/Caves/|Cliff") ? "rock" : "thing", at, n });
            if (list.Count <= 80) Console.WriteLine($"  {n} x {mesh}");
            at += n;
        }
        Console.WriteLine($"{at} things of {list.Count} shapes");
        return list;
    }
}
