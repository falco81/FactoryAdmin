// Tells how the map is stored in the installed game: which classes it is made of, how many of them and how large. Only numbers and names, no content.
// It is the first step to the real landscape in the 3D map.

using System.Text.RegularExpressions;
using CUE4Parse.FileProvider;
using CUE4Parse.UE4.Assets;

public static class Survey
{
    public static int Run(DefaultFileProvider provider)
    {
        var maps = provider.Files.Keys.Where(x => Regex.IsMatch(x, @"/Map/GameLevel01/.*\.umap$", RegexOptions.IgnoreCase)).OrderBy(x => x, StringComparer.Ordinal).ToList();
        Console.WriteLine($"{maps.Count} parts of the map, {provider.Files.Keys.Count(x => x.Contains("/Map/GameLevel01/", StringComparison.OrdinalIgnoreCase))} files");
        var classes = new Dictionary<string, (long Count, ulong Bytes, string Where)>();
        int read = 0, failed = 0;
        foreach (var path in maps)
        {
            try
            {
                if (provider.LoadPackage(path) is not IoPackage package) continue;
                foreach (var x in package.ExportMap)
                {
                    var name = package.ResolveObjectIndex(x.ClassIndex)?.Name.Text ?? "?";
                    var old = classes.TryGetValue(name, out var known) ? known : (Count: 0L, Bytes: 0UL, Where: path);
                    classes[name] = (old.Count + 1, old.Bytes + x.CookedSerialSize, old.Where);
                }
                read++;
            }
            catch (Exception e)
            {
                if (failed++ < 20) Console.WriteLine($"{path}: {e.GetType().Name}: {e.Message.ReplaceLineEndings(" ")}");
            }
        }
        Console.WriteLine($"{read} parts were read, {failed} could not be");
        foreach (var (name, x) in classes.OrderByDescending(x => x.Value.Bytes).Take(400)) Console.WriteLine($"{x.Count,8} {x.Bytes,12} {name}  {x.Where}");
        return read > 0 ? 0 : 1;
    }
}
