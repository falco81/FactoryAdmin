// Reads what the authors of the game tell about its data in CommunityResources/FactoryGame.usmap.
// Properties of the kind "optional" are written without saying what is inside, so the usual reader loses its way in the file.
// Here the missing byte is added. Enumerations have no names in the file, so their plain numbers are used.

using System.Buffers.Binary;
using CUE4Parse.MappingsProvider;
using CUE4Parse.MappingsProvider.Usmap;

public class GameTypes : ITypeMappingsProvider
{
    public TypeMappings? MappingsForGame { get; }

    public GameTypes(string file)
    {
        var bytes = File.ReadAllBytes(file);
        try
        {
            MappingsForGame = new UsmapParser(bytes).Mappings;
        }
        catch (Exception e) when (e is not OutOfMemoryException)
        {
            MappingsForGame = new UsmapParser(Repaired(bytes)).Mappings;
        }
    }

    public void Load(string path, StringComparer? comparer = null) => throw new NotSupportedException();
    public void Load(byte[] bytes, StringComparer? comparer = null) => throw new NotSupportedException();
    public void Reload() { }

    static byte[] Repaired(byte[] b)
    {
        const byte Enum = 26, Struct = 9, Array = 8, Set = 25, Map = 24, Optional = 28, Int = 2;
        int at = 0;
        byte Byte() => b[at++];
        ushort Short() { at += 2; return BinaryPrimitives.ReadUInt16LittleEndian(b.AsSpan(at - 2)); }
        int Number() { at += 4; return BinaryPrimitives.ReadInt32LittleEndian(b.AsSpan(at - 4)); }
        if (Short() != 0x30C4 || Byte() != 1) throw new InvalidDataException("another version of the file");
        if (Number() != 0)
        {
            at += 8;
            int versions = Number();
            at += versions * 20 + 4;
        }
        if (Byte() != 0) throw new InvalidDataException("the file is compressed");
        int sizes = at;
        at += 8;
        int body = at;
        for (int n = Number(); n > 0; n--) { int length = Byte(); at += length; }
        for (int n = Number(); n > 0; n--)
        {
            at += 4;
            int names = Byte();
            at += names * 4;
        }
        var result = new MemoryStream();
        int copied = 0;
        void Keep() { result.Write(b, copied, at - copied); copied = at; }
        void Type()
        {
            int from = at;
            switch (Byte())
            {
                case Enum:
                    at = from;
                    Keep();
                    at++;
                    copied = at; // only the number inside stays
                    Type();
                    Keep();
                    at += 4;
                    copied = at;
                    break;
                case Struct:
                    at += 4;
                    break;
                case Array or Set:
                    Type();
                    break;
                case Map:
                    Type();
                    Type();
                    break;
                case Optional:
                    Keep();
                    result.WriteByte(Int);
                    break;
            }
        }
        for (int n = Number(); n > 0; n--)
        {
            at += 10;
            for (int i = Short(); i > 0; i--)
            {
                at += 7;
                Type();
            }
        }
        at = b.Length;
        Keep();
        var all = result.ToArray();
        BinaryPrimitives.WriteInt32LittleEndian(all.AsSpan(sizes), all.Length - body);
        BinaryPrimitives.WriteInt32LittleEndian(all.AsSpan(sizes + 4), all.Length - body);
        return all;
    }
}
