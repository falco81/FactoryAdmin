// Takes the pictures of items, buildings and unlocks out of the installed game. build.ps1 builds and starts it.
// The modding project knows which picture belongs to what, but its own pictures are white. The real ones are only in the game.
// They stay on this computer and in the package for the own server, they are never a part of FactoryAdmin.
//
//     pictures GAME CONTENT TARGET ENGINE    all of them; CONTENT is the folder Content of the modding project
//     pictures GAME PATH FILE.png ENGINE     a single one, to find out why it is missing

using System.Buffers.Binary;
using System.IO.Compression;
using System.IO.Hashing;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using CUE4Parse.Compression;
using CUE4Parse.Encryption.Aes;
using CUE4Parse.FileProvider;
using CUE4Parse.MappingsProvider;
using CUE4Parse.MappingsProvider.Usmap;
using CUE4Parse.UE4.Assets.Exports.Texture;
using CUE4Parse.UE4.Objects.Core.Misc;
using CUE4Parse.UE4.Objects.Core.Serialization;
using CUE4Parse.UE4.Versions;
using CUE4Parse_Conversion.Options;
using CUE4Parse_Conversion.Textures;

if (args.Length != 4)
{
    Console.WriteLine("Usage: pictures GAME CONTENT TARGET ENGINE");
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
var custom = CustomVersions(Path.Combine(game, "CommunityResources", "CustomVersions.json"));
var types = new List<(string Name, ITypeMappingsProvider Types)>();
foreach (var (name, read) in new (string, Func<ITypeMappingsProvider>)[] { ("FactoryGame.usmap", () => new FileUsmapTypeMappingsProvider(names)), ("source of the engine", () => new TextureTypes(args[3])) })
{
    try
    {
        types.Add((name, read()));
    }
    catch (Exception e)
    {
        Console.WriteLine($"{name} was not understood, going on without it: {e.GetType().Name}: {e.Message.ReplaceLineEndings(" ")}");
    }
}
if (types.Count == 0)
{
    return 1;
}
var provider = Open(custom);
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
var things = Things(args[1]).ToList();
Choose(things.Select(x => x.Paths[0]).Distinct().ToList());
var known = new SortedDictionary<string, string>(StringComparer.Ordinal);
var done = new Dictionary<string, string>();
int failed = 0;
foreach (var (name, paths) in things)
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

DefaultFileProvider Open(FCustomVersionContainer? versions)
{
    var p = new DefaultFileProvider(paks, SearchOption.TopDirectoryOnly, new VersionContainer(EGame.GAME_UE5_6, customVersions: versions), StringComparer.OrdinalIgnoreCase);
    p.MappingsContainer = types[0].Types;
    p.Initialize();
    p.SubmitKey(new FGuid(), new FAesKey(new byte[32]));
    p.Mount();
    return p;
}

// There are more ways to read a texture. The one that reads the most of some pictures is used for all of them.
void Choose(List<string> paths)
{
    var some = paths.Where((_, i) => i % Math.Max(1, paths.Count / 40) == 0).ToList();
    int most = -1;
    var best = (Provider: provider, types[0].Types);
    foreach (var versions in custom == null ? new[] { custom } : [custom, null])
    {
        provider = versions == custom ? best.Provider : Open(versions);
        foreach (var way in types)
        {
            provider.MappingsContainer = way.Types;
            int read = some.Count(x => Picture(x, false) != null);
            Console.WriteLine($"{way.Name}{(versions == null ? "" : ", CustomVersions.json")}: {read} of {some.Count} pictures");
            if (read > most)
            {
                most = read;
                best = (provider, way.Types);
            }
            if (read == some.Count)
            {
                break;
            }
        }
        if (most == some.Count)
        {
            break;
        }
    }
    provider = best.Provider;
    provider.MappingsContainer = best.Types;
}

// The game says in a file which versions of data it uses, in the same form as FModel takes them.
static FCustomVersionContainer? CustomVersions(string file)
{
    if (!File.Exists(file))
    {
        return null;
    }
    try
    {
        // It is UTF-16, usually without the mark at its beginning.
        var bytes = File.ReadAllBytes(file);
        var text = (bytes.Length > 1 && bytes[1] == 0 ? Encoding.Unicode.GetString(bytes) : File.ReadAllText(file)).TrimStart('\uFEFF');
        return new FCustomVersionContainer(Newtonsoft.Json.JsonConvert.DeserializeObject<List<FCustomVersion>>(text));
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

// What a texture consists of, read from the source of the engine that also builds the mod. The game leaves it out of its files, and the
// file of the game that describes everything is not always understood. Only what is stored in a game without the editor counts.
class TextureTypes : ITypeMappingsProvider
{
    public TypeMappings? MappingsForGame { get; } = new();

    public TextureTypes(string engine)
    {
        var folder = Path.Combine(engine, "Engine", "Source", "Runtime", "Engine", "Classes", "Engine");
        MappingsForGame!.Types["Object"] = new Struct(MappingsForGame, "Object", null, [], 0);
        foreach (var (name, parent) in new[] { ("StreamableRenderAsset", "Object"), ("Texture", "StreamableRenderAsset"), ("Texture2D", "Texture") })
        {
            var list = Read(File.ReadAllText(Path.Combine(folder, name + ".h")), "U" + name);
            Console.WriteLine($"{name}: {string.Join(", ", list.Select(x => $"{x.Name} {x.Type.StructType ?? x.Type.Type}"))}");
            int at = 0;
            var properties = new Dictionary<int, PropertyInfo>();
            foreach (var (property, type) in list)
            {
                properties[at] = new PropertyInfo(at++, property, type, 1);
            }
            MappingsForGame.Types[name] = new Struct(MappingsForGame, name, parent, properties, at);
        }
    }

    static List<(string Name, PropertyType Type)> Read(string header, string name)
    {
        // Comments and what is in quotes would only be in the way.
        header = Regex.Replace(header, @"/\*.*?\*/|//[^\n]*|""(\\.|[^""\\\n])*""", m => m.Value[0] == '"' ? "\"\"" : " ", RegexOptions.Singleline).Replace("\\\r\n", " ").Replace("\\\n", " ");
        // Parts for the editor are left out.
        var text = new StringBuilder();
        var on = new Stack<bool>();
        foreach (var line in header.Split('\n').Select(x => x.Trim()))
        {
            var word = Regex.Match(line, @"^#\s*(if|ifdef|ifndef|elif|else|endif)\b(.*)");
            if (word.Success)
            {
                var kind = word.Groups[1].Value;
                if (kind == "endif") on.Pop();
                else if (kind == "else") on.Push(!on.Pop());
                else if (kind == "elif") { on.Pop(); on.Push(false); }
                else on.Push(!Regex.IsMatch(word.Groups[2].Value, @"(?<!!\s*)\bWITH_EDITOR(ONLY_DATA)?\b") && !Regex.IsMatch(word.Groups[2].Value, @"^\s*0\b"));
            }
            else if (!line.StartsWith('#') && on.All(x => x))
            {
                text.Append(line).Append('\n');
            }
        }
        var code = text.ToString();
        var start = Regex.Match(code, $@"\bclass\s+(\w+\s+)*{name}\s*(final\s*)?:[^;{{]*\{{");
        if (!start.Success)
        {
            throw new InvalidDataException($"{name} is not in its header");
        }
        var found = new List<(string, PropertyType)>();
        int depth = 1;
        for (int i = start.Index + start.Length; i < code.Length && depth > 0; i++)
        {
            if (code[i] == '{') depth++;
            else if (code[i] == '}') depth--;
            else if (depth == 1 && string.CompareOrdinal(code, i, "UPROPERTY", 0, 9) == 0)
            {
                i = Closing(code, code.IndexOf('(', i)) + 1;
                int end = code.IndexOf(';', i);
                found.Add(One(code[i..end]));
                i = end;
            }
        }
        return found;
    }

    static int Closing(string code, int open)
    {
        for (int i = open, depth = 0; i < code.Length; i++)
        {
            if (code[i] == '(') depth++;
            else if (code[i] == ')' && --depth == 0) return i;
        }
        throw new InvalidDataException("a bracket is not closed");
    }

    static (string, PropertyType) One(string text)
    {
        while (Regex.Match(text, @"^\s*(UE_DEPRECATED\w*|alignas)\s*\(") is { Success: true } mark)
        {
            text = text[(Closing(text, mark.Length - 1) + 1)..];
        }
        text = Regex.Replace(text, @"\b(enum|class|struct|mutable|const|ENGINE_API)\b|=.*|\{.*", "", RegexOptions.Singleline).Trim();
        var m = Regex.Match(text, @"^(.+?)\s*\b(\w+)\s*(:\s*\d+)?$", RegexOptions.Singleline);
        if (!m.Success)
        {
            throw new InvalidDataException($"not understood: {text}");
        }
        string type = m.Groups[1].Value.Trim(), name = m.Groups[2].Value;
        var plain = m.Groups[3].Success || type == "bool" ? "BoolProperty" : type switch
        {
            "int32" or "int" => "IntProperty",
            "uint32" => "UInt32Property",
            "int64" => "Int64Property",
            "uint64" => "UInt64Property",
            "int16" => "Int16Property",
            "uint16" => "UInt16Property",
            "int8" => "Int8Property",
            "uint8" => "ByteProperty",
            "float" => "FloatProperty",
            "double" => "DoubleProperty",
            "FName" => "NameProperty",
            "FString" => "StrProperty",
            "FText" => "TextProperty",
            _ => "",
        };
        if (plain != "") return (name, new PropertyType(plain));
        if (Regex.IsMatch(type, @"^TArray\s*<\s*(TObjectPtr|U\w+\s*\*)")) return (name, new PropertyType("ArrayProperty", innerType: new PropertyType("ObjectProperty")));
        if (type.StartsWith("TObjectPtr") || type.EndsWith('*')) return (name, new PropertyType("ObjectProperty"));
        if (type.StartsWith("TEnumAsByte") || Regex.IsMatch(type, @"^E[A-Z]\w*$|^Texture\w+$")) return (name, new PropertyType("ByteProperty"));
        if (Regex.IsMatch(type, @"^F[A-Z]\w*$")) return (name, new PropertyType("StructProperty", type[1..]));
        // It is only a problem when a picture really has it.
        return (name, new PropertyType("Unknown"));
    }

    public void Load(string path, StringComparer? comparer = null) { }
    public void Load(byte[] bytes, StringComparer? comparer = null) { }
    public void Reload() { }
}
