'use strict';
/* Simple shapes of buildings for the 3D view, drawn from their sizes. Nothing here comes from the files of the game.
   A piece is [form, x, y, z, width, length, height, colour], metres from the place of the building, z is the bottom. */

const BOX = 0, CYL = 1, RAMP = 2, TUBE = 3, DOME = 4;
const PAINT = {orange: '#e08a3c', dark: '#3b434b', steel: '#8a949d', grey: '#a3a9ad', light: '#c9ced2', concrete: '#b0ada5', asphalt: '#50545a', glass: '#8fc3d8', yellow: '#e6b93c', green: '#5f9e6e', blue: '#4f86b8', red: '#c4553f', wood: '#8a6a48', purple: '#8a62ad', belt: '#4a4f55', pipe: '#c7a25a', water: '#5b9fc4', rail: '#6e645a', white: '#e6eaed'};
const P = PAINT;

const MACHINES = {
  Build_ConstructorMk1: [[BOX, 0, 1, 0, 8, 10, 1, P.dark], [BOX, 0, 1, 1, 7, 8, 4, P.orange], [BOX, 0, 2, 5, 5, 5, 3, P.steel], [BOX, 2.4, -1, 5, 1, 1, 2.6, P.dark]],
  Build_SmelterMk1: [[BOX, 0, 1.5, 0, 6, 9, 1, P.dark], [BOX, 0, 1.5, 1, 5, 7, 3, P.orange], [CYL, 0, 2, 4, 4, 4, 3, P.steel], [CYL, 0, 2, 7, 1.6, 1.6, 2, P.dark]],
  Build_FoundryMk1: [[BOX, 0, 1, 0, 10, 9, 1, P.dark], [BOX, 0, 1, 1, 9, 7, 3, P.orange], [CYL, -2.4, 1.5, 4, 3.6, 3.6, 3.4, P.steel], [CYL, 2.4, 1.5, 4, 3.6, 3.6, 3.4, P.steel], [CYL, 0, -1, 4, 1.2, 1.2, 5, P.dark]],
  Build_AssemblerMk1: [[BOX, 0, 1.5, 0, 10, 15, 1, P.dark], [BOX, 0, 1.5, 1, 9, 12, 4, P.orange], [BOX, 0, 3, 5, 7, 7, 4, P.steel], [BOX, -2, -2, 5, 2, 2, 6, P.dark], [BOX, 2, -2, 5, 2, 2, 6, P.dark]],
  Build_ManufacturerMk1: [[BOX, 0, 1.5, 0, 18, 20, 1, P.dark], [BOX, 0, 1.5, 1, 16, 17, 5, P.orange], [BOX, 0, 4, 6, 12, 9, 4, P.steel], [BOX, 0, -4, 6, 14, 3, 3, P.dark], [CYL, -5, 4, 10, 2, 2, 2, P.dark], [CYL, 5, 4, 10, 2, 2, 2, P.dark]],
  Build_OilRefinery: [[BOX, 0, 0, 0, 10, 20, 1, P.dark], [BOX, 0, 3, 1, 8, 11, 6, P.orange], [CYL, 0, -4, 1, 5, 5, 28, P.steel], [CYL, -2.6, 5, 7, 3, 3, 9, P.light], [CYL, 2.6, 5, 7, 3, 3, 9, P.light], [CYL, 0, -4, 29, 1.6, 1.6, 2, P.red]],
  Build_Packager: [[BOX, 0, 0, 0, 8, 8, 1, P.dark], [BOX, 0, 0, 1, 7, 6, 4, P.orange], [CYL, 0, 0, 5, 4, 4, 7, P.steel]],
  Build_Blender: [[BOX, 0, 0, 0, 18, 16, 1, P.dark], [BOX, 0, 0, 1, 16, 13, 4, P.orange], [CYL, -4, 0, 5, 7, 7, 8, P.steel], [CYL, 4, 0, 5, 7, 7, 8, P.steel], [BOX, 0, 0, 13, 9, 2, 2, P.dark]],
  Build_HadronCollider: [[BOX, 0, 0, 0, 24, 38, 1, P.dark], [CYL, 0, 3, 1, 23, 23, 5, P.orange], [CYL, 0, 3, 6, 15, 15, 8, P.steel], [DOME, 0, 3, 14, 15, 15, 9, P.purple], [BOX, 0, -13, 1, 20, 9, 9, P.dark], [CYL, -7, -13, 10, 3, 3, 21, P.light], [CYL, 7, -13, 10, 3, 3, 21, P.light]],
  Build_Converter: [[BOX, 0, 0, 0, 16, 16, 1, P.dark], [BOX, 0, 0, 1, 14, 14, 5, P.orange], [CYL, 0, 0, 6, 9, 9, 8, P.purple], [BOX, 0, 0, 14, 5, 5, 4, P.dark]],
  Build_QuantumEncoder: [[BOX, 0, 0, 0, 22, 48, 1, P.dark], [BOX, 0, 0, 1, 20, 44, 7, P.orange], [CYL, 0, -11, 8, 13, 13, 11, P.purple], [CYL, 0, 11, 8, 13, 13, 11, P.steel], [BOX, 0, 0, 8, 6, 14, 9, P.dark]],
  Build_MinerMk1: miner(P.grey, 12), Build_MinerMk2: miner(P.orange, 15), Build_MinerMk3: miner(P.yellow, 18),
  Build_OilPump: [[BOX, 0, 0, 0, 8, 14, 2, P.dark], [BOX, 0, 2, 2, 5, 6, 6, P.orange], [BOX, 0, 0, 14, 2, 14, 2, P.orange], [BOX, 0, 1, 2, 1.5, 1.5, 12, P.steel], [CYL, 0, -5.5, 2, 1.2, 1.2, 12, P.steel]],
  Build_WaterPump: [[BOX, 0, 0, -1, 20, 19, 2, P.dark], [CYL, 0, 2, 1, 11, 11, 9, P.orange], [CYL, 0, 2, 10, 6, 6, 10, P.steel], [CYL, 0, 2, -10, 5, 5, 9, P.steel], [BOX, 0, -7, 1, 8, 3, 4, P.steel]],
  Build_FrackingSmasher: [[CYL, 0, 0, 0, 15, 15, 3, P.dark], [CYL, 0, 0, 3, 9, 9, 13, P.orange], [CYL, 0, 0, 16, 5, 5, 6.5, P.steel]],
  Build_FrackingExtractor: [[CYL, 0, 0, 0, 5, 5, 1.5, P.dark], [CYL, 0, 0, 1.5, 3, 3, 4, P.orange]],
  Build_GeneratorCoal: [[BOX, 0, 0, 0, 10, 26, 1, P.dark], [BOX, 0, 4, 1, 9, 14, 10, P.orange], [BOX, 0, -7, 1, 8, 8, 7, P.steel], [CYL, 0, -9, 8, 4, 4, 28, P.grey], [CYL, 0, -9, 34, 4.4, 4.4, 2, P.red]],
  Build_GeneratorFuel: [[BOX, 0, 0, 0, 20, 20, 1, P.dark], [BOX, 0, 0, 1, 17, 17, 9, P.orange], [CYL, -4.5, 2, 10, 6, 6, 12, P.steel], [CYL, 4.5, 2, 10, 6, 6, 12, P.steel], [CYL, -4.5, 2, 22, 3, 3, 5, P.dark], [CYL, 4.5, 2, 22, 3, 3, 5, P.dark]],
  Build_GeneratorNuclear: [[BOX, 0, 0, 0, 36, 43, 2, P.dark], [CYL, 0, -7, 2, 28, 28, 34, P.light], [CYL, 0, -7, 36, 22, 22, 13, P.grey], [BOX, 0, 14, 2, 30, 14, 14, P.orange], [DOME, 0, 14, 16, 13, 13, 8, P.steel]],
  Build_GeneratorBiomass_Automated: burner(), Build_GeneratorBiomass: burner(), Build_GeneratorIntegratedBiomass: [[BOX, 0, 0, 0, 3, 3, 3, P.green]],
  Build_GeneratorGeoThermal: [[CYL, 0, 0, 0, 19, 19, 3, P.dark], [CYL, 0, 0, 3, 13, 13, 11, P.orange], [CYL, 0, 0, 14, 6, 6, 20, P.steel]],
  Build_PowerStorageMk1: [[BOX, 0, 0, 0, 6, 6, 1, P.dark], [BOX, 0, 0, 1, 5, 5, 9, P.yellow], [BOX, 0, 0, 10, 4, 4, 2, P.dark]],
  Build_AlienPowerBuilding: [[CYL, 0, 0, 0, 28, 28, 2, P.dark], [CYL, 0, 0, 2, 14, 14, 18, P.purple], [DOME, 0, 0, 20, 14, 14, 9, P.steel]],
  Build_StorageContainerMk1: [[BOX, 0, 0, 0, 5, 10, 4, P.orange], [BOX, 0, 0, 0.6, 5.2, 9, 0.5, P.dark]],
  Build_StorageContainerMk2: [[BOX, 0, 0, 0, 5, 10, 8, P.orange], [BOX, 0, 0, 0.6, 5.2, 9, 0.5, P.dark], [BOX, 0, 0, 4, 5.2, 9, 0.5, P.dark]],
  Build_StoragePlayer: [[BOX, 0, 0, 0, 2, 2, 1.5, P.orange]], Build_StorageIntegrated: [[BOX, 0, 0, 0, 2, 2, 1.5, P.orange]], Build_StorageBlueprint: [[BOX, 0, 0, 0, 5, 10, 4, P.blue]],
  Build_CentralStorage: [[BOX, 0, 0, 0, 5, 5, 1, P.dark], [CYL, 0, 0, 1, 3, 3, 4, P.purple]],
  Build_IndustrialTank: [[CYL, 0, 0, 0, 14, 14, 1, P.dark], [CYL, 0, 0, 1, 13, 13, 11, P.light]], Build_PipeStorageTank: [[CYL, 0, 0, 0, 6, 6, 1, P.dark], [CYL, 0, 0, 1, 5.4, 5.4, 7, P.light]],
  Build_TrainStation: [[BOX, 0, 0, 0, 16, 34, 1, P.concrete], [BOX, -5.5, 0, 1, 5, 24, 12, P.orange], [BOX, -5.5, 4, 13, 4, 8, 8, P.dark], [BOX, 3, 0, 1, 3, 34, 0.3, P.rail]],
  Build_TrainDockingStation: platform(P.orange), Build_TrainDockingStationLiquid: platform(P.water), Build_TrainPlatformEmpty: [[BOX, 0, 0, 0, 16, 17, 1, P.concrete], [BOX, 3, 0, 1, 3, 17, 0.3, P.rail]], Build_TrainPlatformEmpty_02: [[BOX, 0, 0, 0, 16, 17, 1, P.concrete]],
  Build_TruckStation: [[BOX, 2.5, -5.5, 0, 17, 15, 1, P.dark], [BOX, 6, -5.5, 1, 9, 13, 8, P.orange], [CYL, 6, -5.5, 9, 3, 3, 3.4, P.steel]],
  Build_DroneStation: [[BOX, 0, 0, 0, 24, 24, 2, P.dark], [BOX, 0, -8, 2, 22, 7, 7, P.orange], [CYL, 0, 3, 2, 14, 14, 0.6, P.yellow]],
  Build_TradingPost: [[BOX, -1, 0, 0, 14, 26, 2, P.dark], [BOX, -2, -6, 2, 11, 12, 6, P.orange], [BOX, -2, 6, 2, 11, 10, 9, P.light], [CYL, -4, 9, 11, 1, 1, 4.5, P.dark]],
  Build_SpaceElevator: [[CYL, 0, 0, 0, 54, 54, 3, P.dark], [CYL, 0, 0, 3, 34, 34, 8, P.orange], [CYL, 0, 0, 11, 14, 14, 40, P.light], [CYL, 0, 0, 51, 8, 8, 67, P.steel], [CYL, 0, 0, 118, 0.8, 0.8, 900, P.white]],
  Build_ResourceSink: [[BOX, 2, 0, 0, 16, 14, 1, P.dark], [BOX, 2, 0, 1, 13, 12, 8, P.orange], [CYL, 3, 0, 9, 8, 8, 9.2, P.purple]], Build_ResourceSinkShop: [[BOX, 0, 0, 0, 4, 6, 5, P.purple]],
  Build_Mam: [[BOX, 0, 0, 0, 8, 6, 1, P.dark], [BOX, 0, 0, 1, 6, 4, 3, P.light], [BOX, 0, 1, 4, 5, 1, 2, P.blue]], Build_WorkBench: [[BOX, 0, 0, 0, 3, 5, 1.2, P.steel], [BOX, -1, 0, 1.2, 0.6, 4, 1.3, P.orange]], Build_Workshop: [[BOX, 0, 0, 0, 6, 10, 1.2, P.steel], [BOX, -2, 0, 1.2, 1, 9, 3, P.orange]],
  Build_BlueprintDesigner: designer(32), Build_BlueprintDesigner_MK2: designer(40), Build_BlueprintDesigner_Mk3: designer(48),
  Build_RadarTower: [[BOX, 0, 0, 0, 10, 10, 3, P.dark], [BOX, 0, 0, 3, 4, 4, 95, P.orange], [CYL, 0, 0, 98, 9, 9, 6, P.light], [CYL, 0, 0, 104, 1, 1, 14, P.dark]],
  Build_Portal: [[BOX, 0, 0, 0, 8, 8, 1, P.dark], [BOX, 0, 0, 1, 2, 7, 11, P.purple]], Build_PortalSatellite: [[BOX, 0, 0, 0, 8, 8, 1, P.dark], [BOX, 0, 0, 1, 2, 7, 9, P.purple]], Build_LookoutTower: [[BOX, 0, 0, 0, 1.4, 1.4, 18, P.steel], [BOX, 0, 0, 18, 6, 6, 1, P.orange]],
  Build_LandingPad: [[CYL, 0, 0, 0, 12, 12, 2, P.blue]], Build_JumpPadAdjustable: [[BOX, 0, 0, 0, 6, 6, 1.4, P.yellow]], Build_PipeHyperStart: [[TUBE, -1, 0, 0, 3, 3, 3, P.glass]],
  Build_PowerPoleMk1: pole(7, 1.2), Build_PowerPoleMk2: pole(8.5, 1.8), Build_PowerPoleMk3: pole(10, 2.4), Build_PowerTower: tower(28), Build_PowerTowerPlatform: tower(32), Build_PowerSwitch: [[BOX, 0, 0, 0, 1, 2, 3, P.red]], Build_PriorityPowerSwitch: [[BOX, 0, 0, 0, 2, 1, 3, P.red]],
  Build_ConveyorPole: [[BOX, 0, 0, 0, 0.5, 1.8, 0.9, P.steel]], Build_ConveyorPoleStackable: [[BOX, 0, -1.2, 0, 0.3, 0.3, 2, P.steel], [BOX, 0, 1.2, 0, 0.3, 0.3, 2, P.steel], [BOX, 0, 0, 0.6, 0.3, 2.4, 0.3, P.steel]],
  Build_PipelineSupport: [[BOX, 0, 0, 0, 0.5, 0.8, 1.2, P.steel]], Build_PipeSupportStackable: [[BOX, 0, -0.9, 0, 0.3, 0.3, 2, P.steel], [BOX, 0, 0.9, 0, 0.3, 0.3, 2, P.steel], [BOX, 0, 0, 0.9, 0.3, 1.8, 0.2, P.steel]], Build_HyperPoleStackable: [[BOX, 0, -1.2, 0, 0.3, 0.3, 4, P.steel], [BOX, 0, 1.2, 0, 0.3, 0.3, 4, P.steel], [BOX, 0, 0, 2.6, 0.3, 2.4, 0.2, P.steel]], Build_PipeHyperSupport: [[BOX, 0, 0, 0, 0.5, 1, 1, P.steel]],
  Build_ResourceSinkInfo: [[BOX, 0, 0, 0, 1, 2, 2, P.purple]], Build_SpaceElevatorPlatform: [[BOX, 0, 0, 0, 8, 8, 1, P.dark]],
  BP_Truck: [[BOX, 3.4, 0, 1, 3, 3.6, 3.2, P.orange], [BOX, -1.6, 0, 1, 6.6, 3.8, 3.6, P.steel], [BOX, 0, 0, 0.3, 9, 3.4, 0.8, P.dark]], BP_Tractor: [[BOX, 1.6, 0, 0.8, 3, 2.4, 2.4, P.orange], [BOX, -1.8, 0, 0.8, 3, 2.8, 1.8, P.steel], [BOX, 0, 0, 0.3, 6.4, 3, 0.6, P.dark]], BP_Explorer: [[BOX, 0, 0, 0.6, 4.8, 2.6, 1, P.orange], [BOX, -0.4, 0, 1.6, 2.4, 2.2, 1.1, P.dark]], BP_Golfcart: [[BOX, 0, 0, 0.3, 2.4, 1.4, 0.7, P.orange], [BOX, 0, 0, 1.7, 1.8, 1.3, 0.1, P.light]], BP_GolfcartGold: [[BOX, 0, 0, 0.3, 2.4, 1.4, 1, P.yellow]],
  BP_Locomotive: [[BOX, 0, 0, 0.4, 16, 3.2, 0.9, P.dark], [BOX, 0, 0, 1.3, 15, 3.4, 3.2, P.orange], [BOX, 4.5, 0, 4.5, 5, 3, 1, P.dark]], BP_FreightWagon: [[BOX, 0, 0, 0.4, 16, 3.2, 0.9, P.dark], [BOX, 0, 0, 1.3, 14, 3.6, 3.8, P.steel]], BP_DroneTransport: [[BOX, 0, 0, 0, 4, 2.4, 1.4, P.orange], [BOX, 0, 0, 1.4, 1.2, 7, 0.4, P.dark]],
  BP_Crate: [[BOX, 0, 0, 0, 1.2, 1.2, 1.2, P.yellow]], BP_DropPod: [[CYL, 0, 0, 0, 5, 5, 4, P.light], [DOME, 0, 0, 4, 5, 5, 2.4, P.red]], Char_SpaceRabbit: [[BOX, 0, 0, -0.4, 1, 0.6, 0.7, P.green]],
  Char_Player: [[BOX, 0, -0.17, -0.9, 0.24, 0.22, 0.8, P.dark], [BOX, 0, 0.17, -0.9, 0.24, 0.22, 0.8, P.dark], [BOX, 0, 0, -0.15, 0.36, 0.6, 0.65, '#e8863a'], [BOX, -0.28, 0, -0.1, 0.24, 0.46, 0.55, P.grey], [BOX, 0, -0.4, -0.1, 0.18, 0.16, 0.6, '#e8863a'], [BOX, 0, 0.4, -0.1, 0.18, 0.16, 0.6, '#e8863a'], [CYL, 0, 0, 0.5, 0.38, 0.38, 0.2, P.white], [DOME, 0, 0, 0.7, 0.38, 0.38, 0.2, P.white], [BOX, 0.14, 0, 0.56, 0.12, 0.3, 0.16, '#2b3a44']],
};
function miner(colour, height) { return [[BOX, 0, 0, 0, 6, 14, 1, P.dark], [BOX, 0, 4, 1, 5, 5, 4, colour], [BOX, 0, -2, 1, 5, 6, height - 6, colour], [CYL, 0, -2, height - 5, 3, 3, 5, P.steel]]; }
function burner() { return [[BOX, 0, 0, 0, 8, 8, 1, P.dark], [CYL, 0, 0, 1, 6, 6, 5, P.green], [CYL, 0, 0, 6, 2, 2, 2, P.dark]]; }
function platform(colour) { return [[BOX, 0, 0, 0, 16, 34, 1, P.concrete], [BOX, -4.5, 0, 1, 7, 24, 14, colour], [BOX, 0, 0, 15, 14, 8, 5, P.steel], [BOX, 3, 0, 1, 3, 34, 0.3, P.rail]]; }
function designer(n) { const o = n / 2 - 0.4, l = [[BOX, 0, 0, 0, n, n, 0.5, P.blue]]; for (const x of [-o, o]) for (const y of [-o, o]) l.push([BOX, x, y, 0.5, 0.8, 0.8, n, P.steel]); return l; }
function frame(l, w, high, colour) { const o = [], t = 0.4; for (const z of [-high / 2, high / 2 - t]) for (const k of [-1, 1]) o.push([BOX, 0, k * (w - t) / 2, z, l, t, t, colour], [BOX, k * (l - t) / 2, 0, z, t, w, t, colour]); for (const x of [-1, 1]) for (const y of [-1, 1]) o.push([BOX, x * (l - t) / 2, y * (w - t) / 2, -high / 2, t, t, high, colour]); return o; }
function pole(height, wide) { return [[CYL, 0, 0, 0, 0.5, 0.5, height, P.steel], [BOX, 0, 0, height - 0.6, wide, wide, 0.5, P.dark]]; }
function tower(height) { return [[BOX, 0, 0, 0, 4, 4, 1, P.dark], [BOX, 0, 0, 1, 1.6, 1.6, height - 1, P.steel], [BOX, 0, 0, height - 3, 1, 9, 0.8, P.steel]]; }

/** Pieces laid along a way: belts, pipes, rails, wires. Width and height across it, x and length belong to the way. */
const WAYS = [
  [/PowerLine/, [[BOX, 0, 0, 0, 1, 0.09, 0.09, '#20262b']]], [/PipeHyper/, [[TUBE, 0, 0, -0.9, 1, 1.8, 1.8, P.glass]]], [/Pipe/, [[TUBE, 0, 0, -0.65, 1, 1.3, 1.3, P.pipe]]],
  [/Railroad/, [[BOX, 0, 0, -0.2, 1, 3, 0.25, P.rail], [BOX, 0, -0.85, 0.05, 1, 0.16, 0.25, P.light], [BOX, 0, 0.85, 0.05, 1, 0.16, 0.25, P.light]]],
  [/./, [[BOX, 0, 0, -0.25, 1, 1.9, 0.25, P.belt], [BOX, 0, -0.95, -0.25, 1, 0.12, 0.4, P.orange], [BOX, 0, 0.95, -0.25, 1, 0.12, 0.4, P.orange]]],
];

const colourOf = (c) => /Asphalt/.test(c) ? P.asphalt : /Glass|Window/.test(c) ? P.glass : /Concrete|Polished|Pillar/.test(c) ? P.concrete : /Metal|Steel|Frame|Catwalk|Fence|Railing|Walkway|Grip/.test(c) ? P.grey : /Orange/.test(c) ? P.orange : /Wall/.test(c) ? '#b9b3a6' : /Foundation|Ramp/.test(c) ? '#9aa0a3' : /^FP_Wood/.test(c) ? P.wood : P.grey;

/** What to draw for a class: {pieces, along: 0 nothing, 1 the length goes along X, 2 along Z}. */
const SHAPES = new Map();
function shapeOf(cls, way) {
  const key = cls + (way ? '|' : ''); let s = SHAPES.get(key);
  if (!s) SHAPES.set(key, s = way ? {pieces: WAYS.find(([r]) => r.test(cls))[1], along: 1} : makeShape(cls.replace(/_C$/, '')));
  return s;
}
function makeShape(c) {
  if (MACHINES[c]) return {pieces: MACHINES[c], along: 0};
  const n = c.replace(/^Build_/, ''), paint = colourOf(n);
  const size = /_?(\d+)x(\d+|Half)(?:x(\d+|Half))?(?!\d)/.exec(n), m = (v) => v === 'Half' ? 0.5 : Number(v);
  if (/^ConveyorLift.*_(Top|Bottom)/.test(n)) return {pieces: [[BOX, 0, 0, -0.9, 2.2, 2.1, 2, P.belt]], along: 0};
  if (/^ConveyorLift/.test(n)) return {pieces: [[BOX, 0, 0, 0, 1.9, 1.9, 1, P.belt], [BOX, -1, 0, 0, 0.3, 2.1, 1, P.orange]], along: 2};
  if (/Vertical_(\d+)m/.test(n)) return {pieces: [[BOX, 0, 0, 0, 0.5, 0.5, Number(/Vertical_(\d+)m/.exec(n)[1]), paint]], along: 0};
  if (/Beam/.test(n) && !/^SS_|Emissive|Ramp|SideMount/.test(n)) { const w = size ? Math.min(4, m(size[2])) : 1; return {pieces: [[BOX, 0, 0, -w / 2, 1, w, w, paint]], along: 1, whole: 4}; }
  if (/Pillar/.test(n)) { const w = /Small/.test(n) ? 2 : 4; return {pieces: [[BOX, 0, 0, 0, w, w, 4, paint]], along: 0}; }
  if (/^Foundation_Frame|^Flat_Frame/.test(n)) return {pieces: frame(8, 8, /Flat/.test(n) ? 1 : 4, paint), along: 0};
  if (/ConveyorAttachment|RatioSplitter|RatioMerger/.test(n)) return {pieces: [[BOX, 0, 0, -1, 3.8, 3.8, 0.8, P.dark], [BOX, 0, 0, -0.2, 3.4, 3.4, 1.4, /Smart|Program/.test(n) ? P.blue : P.orange]], along: 0};
  if (/PipelineJunction|HypertubeTJunction|HypertubeJunction/.test(n)) return {pieces: [[BOX, 0, 0, -0.8, 2.4, 2.4, 1.6, P.pipe]], along: 0};
  if (/PipelinePump|^Valve/.test(n)) return {pieces: [[TUBE, 0, 0, -0.75, 3.6, 1.5, 1.5, P.yellow]], along: 0};
  if (/FlowIndicator/.test(n)) return {pieces: [[BOX, 0, 0, -0.75, 0.5, 1.5, 1.5, P.dark]], along: 0};
  if (/Railroad.*(Signal|SwitchControl)/.test(n)) return {pieces: [[CYL, 0, 0, 0, 0.3, 0.3, 4, P.dark], [BOX, 0, 0, 3.2, 0.6, 0.8, 1.2, P.green]], along: 0};
  if (/Sign/.test(n)) return {pieces: [[BOX, 0, 0, -0.5, 0.15, /Huge|Billboard/.test(n) ? 8 : /Large/.test(n) ? 4 : /VeryWide/.test(n) ? 4 : /Wide|Medium/.test(n) ? 2 : 1, /Huge|Billboard/.test(n) ? 4 : 1, P.blue]], along: 0};
  if (/Fence|Railing/.test(n) && !/Wall/.test(n)) return {pieces: [[BOX, 0, 0, 0, 0.12, 4, 1.1, paint]], along: 0};
  if (/Light|Lamp/.test(n)) return {pieces: [[BOX, 0, 0, 0, 0.4, 0.4, /Street|Pole/.test(n) ? 6 : 0.6, P.yellow]], along: 0};
  if (/Wall|Gate_Automated/.test(n) && !/Attachment|Support|Pole|Light|Hole|Cap|Curved/.test(n)) { const long = size ? m(size[1]) : 8, high = size ? m(size[2]) : 4; return {pieces: [[BOX, 0, 0, 0, 0.4, long, high, paint]], along: 0}; }
  if (/^Frame_(Wall|Door|Dome)/.test(n)) return {pieces: [[BOX, 0, 0, 0, 0.4, size ? m(size[1]) : 8, size ? m(size[2]) : 8, paint]], along: 0};
  if (/Catwalk|Walkway/.test(n)) return {pieces: [[BOX, 0, 0, 0, size ? m(size[1]) : 4, size ? m(size[2]) : 4, 0.2, paint]], along: 0};
  if (/FoundationPassthrough/.test(n)) return {pieces: [[BOX, 0, 0, -0.6, 2, 2, 1.2, P.dark]], along: 0};
  if (/Ramp|Stair|QuarterPipe/.test(n) && size) { const high = m(size[3] || size[2]), l = m(size[1]); return {pieces: [[/Inverted|Down/.test(n) ? BOX : RAMP, 0, 0, -high / 2, l, 8, high, paint]], along: 0}; }
  if (/Foundation|^Metal[FG]_|Block|Roof|Asphalt|_Floor_/.test(n)) { const l = size ? m(size[1]) : 8, w = size && size[3] ? m(size[2]) : 8, high = size ? m(size[3] || (size[2] === '8' ? '1' : size[2])) : 1; return {pieces: [[BOX, 0, 0, -high / 2, l, w, high, paint]], along: 0}; }
  if (/^Concrete_Cylinder/.test(n) && size) return {pieces: [[CYL, 0, 0, 0, m(size[1]), m(size[1]), m(size[2]), paint]], along: 0};
  if (/DomeCap|Dome/.test(n)) return {pieces: [[DOME, 0, 0, 0, 8, 8, 4, paint]], along: 0};
  if (/Pole/.test(n)) return {pieces: [[BOX, 0, 0, 0, 0.4, 0.4, 2, P.steel]], along: 0};
  if (/Hole|Attachment|Support|FlowInd/.test(n)) return {pieces: [[BOX, 0, 0, -0.4, 0.5, 1, 0.8, P.steel]], along: 0};
  return {pieces: [[BOX, 0, 0, 0, 1.2, 1.2, 1.2, paint]], along: 0};
}
