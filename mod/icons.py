"""Takes the pictures of items, buildings and unlocks out of the modding project.

Runs inside the Unreal Editor, build.ps1 starts it. The pictures stay on the computer of the administrator and in the
package that is uploaded to the own server, they are never a part of FactoryAdmin.

    python icons.py CONTENT    only prints how many pictures would be found, without the engine
"""
import json
import os
import re
import sys

KINDS = re.compile(r'(Desc|BP_EquipmentDescriptor|BP_ItemDescriptor|Schematic|Research|CustomizerUnlock|ResourceSink)', re.I)
PATHS = re.compile(rb'/Game/FactoryGame/([\w\-/ ]+)\x00')
FRAMES = re.compile(r'/BuildMenu/|/InventorySlots/|/(BPW|Widget|MI|M|SM|SK|ABP|BP|Desc|Recipe|Schematic|Build)_[^/]*$', re.I)
PICTURE = re.compile(r'(IconDesc_|TXUI_|Icon|_(64|128|256|512)$|/UI/)', re.I)


def candidates(names):
    """Paths of what may be the picture of a class, the most probable first."""
    good = [n for n in dict.fromkeys(names) if not FRAMES.search(n) and PICTURE.search(n)]
    return sorted(good, key=lambda n: 0 if 'IconDesc_' in n else 1 if 'Icon' in n else 2)


def sized(root, path):
    """Names in a class end without the number that says how large the picture is, 256 is enough."""
    for size in ('_256', '_512', '', '_128', '_64'):
        if os.path.isfile(os.path.join(root, path + size + '.uasset')):
            return path + size
    return ''


def find(content):
    root, out = os.path.join(content, 'FactoryGame'), {}
    for folder, _, files in os.walk(root):
        for f in files:
            name, ext = os.path.splitext(f)
            if ext != '.uasset' or not KINDS.match(name):
                continue
            with open(os.path.join(folder, f), 'rb') as x:
                paths = [p.decode() for p in PATHS.findall(x.read())]
            paths = [x for x in (sized(root, p) for p in candidates(paths)) if x]
            if paths:
                out[name] = paths
    return out


def export(target):
    import unreal
    content = unreal.Paths.convert_relative_path_to_full(unreal.Paths.project_content_dir())
    known, done = {}, {}
    for name, paths in sorted(find(content).items()):
        for path in paths:
            if path not in done:
                done[path] = save(unreal, path, target, len(done))
            if done[path]:
                known[name] = done[path]
                break
    if known:
        with open(os.path.join(target, 'icons.json'), 'w') as f:
            json.dump(known, f, indent=0, sort_keys=True)
    unreal.log('FactoryAdmin: %d pictures for %d things' % (len([x for x in done.values() if x]), len(known)))


def save(unreal, path, target, number):
    """Writes one picture and returns the name of its file, nothing when it is not a picture."""
    try:
        texture = unreal.load_asset('/Game/FactoryGame/' + path)
        if not isinstance(texture, unreal.Texture2D):
            return ''
        name = re.sub(r'[^A-Za-z0-9_\-]', '_', path.rsplit('/', 1)[-1]) + '_%d.png' % number
        task = unreal.AssetExportTask()
        task.object = texture
        task.filename = os.path.join(target, name)
        task.exporter = unreal.TextureExporterPNG()
        task.automated = True
        task.prompt = False
        task.replace_identical = True
        unreal.Exporter.run_asset_export_task(task)
        return name if os.path.isfile(task.filename) else ''
    except Exception as e:  # one picture less is no reason to lose the others
        unreal.log_warning('FactoryAdmin: %s: %s' % (path, e))
        return ''


if os.environ.get('FACTORYADMIN_ICONS'):
    export(os.environ['FACTORYADMIN_ICONS'])
elif len(sys.argv) > 1:
    found = find(sys.argv[1])
    print(len(found), 'things,', len({x[0] for x in found.values()}), 'pictures')
