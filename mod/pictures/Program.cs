// Takes the pictures of items, buildings and unlocks out of the installed game. build.ps1 builds and starts it.
// The modding project knows which picture belongs to what, but its own pictures are white. The real ones are only in the game.
// They stay on this computer and in the package for the own server, they are never a part of FactoryAdmin.
//
//     pictures GAME CONTENT TARGET    all of them; CONTENT is the folder Content of the modding project
//     pictures GAME PATH FILE.png     a single one, to find out why it is missing

using System.Buffers.Binary;
using System.IO.Compression;
using System.IO.Hashing;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using CUE4Parse.Compression;
using CUE4Parse.Encryption.Aes;
using CUE4Parse.FileProvider;
using CUE4Parse.MappingsProvider.Usmap;
using CUE4Parse.UE4.Assets.Exports.Texture;
using CUE4Parse.UE4.Objects.Core.Misc;
using CUE4Parse.UE4.Objects.Core.Serialization;
using CUE4Parse.UE4.Versions;
using CUE4Parse_Conversion.Options;
using CUE4Parse_Conversion.Textures;

if (args.Length != 3)
{
    Console.WriteLine("Usage: pictures GAME CONTENT TARGET");
    return 2;
}
string game = args[0], target = args[2];
var paks = Path.Combine(game, "FactoryGame", "Content", "Paks");
var names = Path.Combine(game, "CommunityResources", "FactoryGame.usmap");
if (!Directory.Exists(paks) || !File.Exists(names))
{
    Console.WriteLine($"This is not a folder of the game: {game}");
    return 3;
}

OodleHelper.Initialize(Path.Combine(AppContext.BaseDirectory, OodleHelper.OodleFileName));
var versions = new VersionContainer(EGame.GAME_UE5_6, customVersions: CustomVersions(Path.Combine(game, "CommunityResources", "CustomVersions.json")));
using var provider = new DefaultFileProvider(paks, SearchOption.TopDirectoryOnly, versions, StringComparer.OrdinalIgnoreCase);
provider.MappingsContainer = new FileUsmapTypeMappingsProvider(names);
provider.Initialize();
provider.SubmitKey(new FGuid(), new FAesKey(new byte[32]));
provider.Mount();
Console.WriteLine($"{provider.Files.Count} files in the game");

if (!Directory.Exists(args[1]))
{
    var one = Picture(args[1], true);
    if (one == null)
    {
        return 1;
    }
    File.WriteAllBytes(target, one);
    return 0;
}

Directory.CreateDirectory(target);
var known = new SortedDictionary<string, string>(StringComparer.Ordinal);
var done = new Dictionary<string, string>();
int failed = 0;
foreach (var (name, paths) in Things(args[1]))
{
    foreach (var path in paths)
    {
        if (!done.TryGetValue(path, out var file))
        {
            file = "";
            // The first few reasons are enough, usually they are all the same.
            var picture = Picture(path, failed < 20);
            if (picture != null)
            {
                file = $"{Regex.Replace(path[(path.LastIndexOf('/') + 1)..], @"[^A-Za-z0-9_\-]", "_")}_{done.Count}.png";
                File.WriteAllBytes(Path.Combine(target, file), picture);
            }
            else
            {
                failed++;
            }
            done[path] = file;
        }
        if (file != "")
        {
            known[name] = file;
            break;
        }
    }
}
int taken = done.Values.Count(x => x != "");
Console.WriteLine($"{taken} pictures for {known.Count} things, {failed} could not be read");
if (taken == 0)
{
    return 1;
}
File.WriteAllText(Path.Combine(target, "icons.json"), JsonSerializer.Serialize(known));
return 0;

// The game says in a file which versions of data it uses, in the same form as FModel takes them.
static FCustomVersionContainer? CustomVersions(string file)
{
    if (!File.Exists(file))
    {
        return null;
    }
    try
    {
        return new FCustomVersionContainer(Newtonsoft.Json.JsonConvert.DeserializeObject<List<FCustomVersion>>(File.ReadAllText(file)));
    }
    catch (Exception e)
    {
        Console.WriteLine($"CustomVersions.json was not understood, going on without it: {e.Message}");
        return null;
    }
}

byte[]? Picture(string path, bool say)
{
    try
    {
        var full = path.StartsWith("FactoryGame/") ? path : "FactoryGame/Content/FactoryGame/" + path;
        if (!provider.TryLoadPackage(full + ".uasset", out var package))
        {
            var name = "/" + path[(path.LastIndexOf('/') + 1)..] + ".uasset";
            var other = provider.Files.Keys.Where(x => x.EndsWith(name, StringComparison.OrdinalIgnoreCase)).Take(3);
            if (say) Console.WriteLine($"{path}: not in the game {string.Join(", ", other)}");
            return null;
        }
        var texture = package.GetExports().OfType<UTexture2D>().FirstOrDefault();
        var options = new ExportOptions();
        var picture = texture?.Decode(256, options) ?? texture?.Decode(options);
        if (picture == null)
        {
            if (say) Console.WriteLine($"{path}: no picture inside");
            return null;
        }
        return Png(picture);
    }
    catch (Exception e) // one picture less is no reason to lose the others
    {
        if (say) Console.WriteLine($"{path}: {e.GetType().Name}: {e.Message.ReplaceLineEndings(" ")}");
        return null;
    }
}

static byte[] Png(CTexture picture)
{
    // Where red, green, blue and alpha are in the bytes of one point.
    int[] order = picture.PixelFormat switch
    {
        EPixelFormat.PF_B8G8R8A8 => [2, 1, 0, 3],
        EPixelFormat.PF_R8G8B8A8 => [0, 1, 2, 3],
        EPixelFormat.PF_G8 => [0, 0, 0],
        _ => throw new NotSupportedException($"points of the kind {picture.PixelFormat}"),
    };
    int size = order.Length == 4 ? 4 : 1, line = picture.Width * order.Length + 1;
    var points = new byte[line * picture.Height]; // every line begins with a zero, which means no filter
    for (int y = 0; y < picture.Height; y++)
    {
        for (int x = 0; x < picture.Width; x++)
        {
            for (int i = 0; i < order.Length; i++)
            {
                points[y * line + 1 + x * order.Length + i] = picture.Data[(y * picture.Width + x) * size + order[i]];
            }
        }
    }
    var head = new byte[13];
    BinaryPrimitives.WriteInt32BigEndian(head, picture.Width);
    BinaryPrimitives.WriteInt32BigEndian(head.AsSpan(4), picture.Height);
    head[8] = 8;
    head[9] = (byte)(order.Length == 4 ? 6 : 2);
    using var packed = new MemoryStream();
    using (var zlib = new ZLibStream(packed, CompressionLevel.Optimal, true))
    {
        zlib.Write(points);
    }
    using var file = new MemoryStream();
    file.Write([0x89, (byte)'P', (byte)'N', (byte)'G', 13, 10, 26, 10]);
    foreach (var (kind, data) in new[] { ("IHDR", head), ("IDAT", packed.ToArray()), ("IEND", []) })
    {
        var part = new byte[data.Length + 12];
        BinaryPrimitives.WriteInt32BigEndian(part, data.Length);
        Encoding.ASCII.GetBytes(kind).CopyTo(part, 4);
        data.CopyTo(part, 8);
        BinaryPrimitives.WriteUInt32BigEndian(part.AsSpan(data.Length + 8), Crc32.HashToUInt32(part.AsSpan(4, data.Length + 4)));
        file.Write(part);
    }
    return file.ToArray();
}

// Every class of the project with paths of what may be its picture, the most probable first.
IEnumerable<(string Name, List<string> Paths)> Things(string content)
{
    var kinds = new Regex("^(Desc|BP_EquipmentDescriptor|BP_ItemDescriptor|Schematic|Research|CustomizerUnlock|ResourceSink)", RegexOptions.IgnoreCase);
    var paths = new Regex(@"/Game/FactoryGame/([\w\-/ ]+)\x00");
    var frames = new Regex("/BuildMenu/|/InventorySlots/|/(BPW|Widget|MI|M|SM|SK|ABP|BP|Desc|Recipe|Schematic|Build)_[^/]*$", RegexOptions.IgnoreCase);
    var pictures = new Regex("(IconDesc_|TXUI_|Icon|_(64|128|256|512)$|/UI/)", RegexOptions.IgnoreCase);
    foreach (var file in Directory.EnumerateFiles(Path.Combine(content, "FactoryGame"), "*.uasset", SearchOption.AllDirectories).Order(StringComparer.Ordinal))
    {
        var name = Path.GetFileNameWithoutExtension(file);
        if (!kinds.IsMatch(name))
        {
            continue;
        }
        var found = paths.Matches(Encoding.Latin1.GetString(File.ReadAllBytes(file))).Select(m => m.Groups[1].Value).Distinct()
            .Where(p => !frames.IsMatch(p) && pictures.IsMatch(p))
            .OrderBy(p => p.Contains("IconDesc_") ? 0 : p.Contains("Icon") ? 1 : 2)
            .Select(p => Sized(content, p)).Where(p => p != "").ToList();
        if (found.Count > 0)
        {
            yield return (name, found);
        }
    }
}

// Names in a class end without the number that says how large the picture is, 256 is enough.
static string Sized(string content, string path) =>
    new[] { "_256", "_512", "", "_128", "_64" }.Select(size => path + size).FirstOrDefault(p => File.Exists(Path.Combine(content, "FactoryGame", p + ".uasset"))) ?? "";
