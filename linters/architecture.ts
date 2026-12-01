import { defineAnalyzer, type Pass } from "tsk";
import { globToRegExp } from "./internal/glob";
import { unquote } from "./internal/strconv";

interface Layer {
  /** The name mayImport refers to. Setting a preset's layer updates it. */
  name: string;
  /** Module-relative package globs, as "internal/*". Each match is a member. */
  packages?: string[];
  /** Layers and groups the layer may import, besides its own members. */
  mayImport?: string[];
  /** Further layers and groups that the layer's test files may import. */
  mayImportInTests?: string[];
  /** Forbid members of the layer from importing each other. */
  isolated?: boolean;
  /** Advice added to findings about the layer's imports. */
  message?: string;
}

interface Group {
  /** The name mayImport refers to. */
  name: string;
  /** Import paths, each matching the package and the packages beneath it. */
  packages: string[];
}

interface Config {
  /** A preset architecture: clean, hexagonal, layered, modular, mvc, or onion. */
  preset: string;
  /** Layers, in matching order after the preset's. */
  layers: Layer[];
  /** Groups of packages outside the module. */
  groups: Group[];
  /** Report packages that belong to no layer. */
  strict: boolean;
}

export default defineAnalyzer<Config>({
  name: "architecture",
  doc: `check imports against a model of layers

Each layer names module-relative package globs. A package matching one, and
the packages beneath it, form a member of that layer; the first matching
layer wins. A layer may import its own members, unless it is isolated, and
the layers and groups in mayImport. Test files may also import those in
mayImportInTests. Main packages wire everything together and are not checked.
Other packages belong to no layer, and are not checked unless strict is set.

Groups name packages outside the module. The built-in groups are std, the
standard library without I/O; std-io, the standard library packages that do
I/O, such as os, net/http, and database/sql; and third-party, every other
package. Presets also refer to libraries, empty until configured, for the
modules their inner layers may import.

A preset supplies layers, which still need packages:

- layered: presentation, application, domain, infrastructure. Each layer
  imports only the layers beneath it.
- hexagonal: domain, shared, adapter. Isolated domains import shared
  packages; isolated adapters import domains and shared packages.
- onion: domain-model, domain-service, application, adapter. Each imports
  only layers inside it, and isolated adapters wrap all of them.
- clean: entity, use-case, interface-adapter, framework. Each imports only
  layers inside it.
- mvc: model, view, controller. Views import models; controllers import both.
- modular: module, shared. Isolated modules import shared packages.

Inner layers of hexagonal, onion, and clean import only std and libraries,
except in tests. Every other layer imports any package outside the module.`,
  enabledByDefault: false,
  config: { preset: "", layers: [], groups: [], strict: false },
  run(pass) {
    const module = pass.module;
    if (module === undefined || pass.pkg.name() === "main") {
      return;
    }
    const model = new Model(module.path, pass.config);
    // An external test package belongs with the package it tests.
    const relative = model.relative(pass.pkg.path().replace(/_test$/, ""));
    if (relative === undefined || !model.active) {
      return;
    }
    const from = model.member(relative);
    if (from === undefined) {
      if (pass.config.strict && pass.files.length > 0) {
        const name = pass.files[0]!.name!;
        pass.report({ pos: name.pos(), end: name.end(), message: `package ${relative} belongs to no layer` });
      }
      return;
    }
    const advice = from.layer.message === "" ? "" : `: ${from.layer.message}`;
    for (const file of pass.files) {
      const test = pass.fset.file(file.fileStart)!.name().endsWith("_test.go");
      for (const spec of file.imports) {
        const path = unquote(spec!.path!.value);
        const target = path === null ? undefined : model.forbidden(from, path, test);
        if (target !== undefined) {
          const message = `${describe(from)} must not import ${target}${advice}`;
          pass.report({ pos: spec!.pos(), end: spec!.end(), message });
        }
      }
    }
  },
});

type ConfiguredLayer = Pass<Config>["config"]["layers"][number];

interface ResolvedLayer {
  name: string;
  patterns: { segments: number; pattern: RegExp }[];
  mayImport: string[];
  mayImportInTests: string[];
  isolated: boolean;
  message: string;
}

// Member is one match of a layer's globs. Packages with the same layer and
// root belong to the same member.
interface Member {
  layer: ResolvedLayer;
  root: string;
}

class Model {
  private readonly layers: ResolvedLayer[];
  private readonly groups: Map<string, (path: string) => boolean>;

  constructor(
    private readonly module: string,
    config: Pass<Config>["config"],
  ) {
    this.layers = resolveLayers(config.preset, config.layers);
    this.groups = resolveGroups(config.groups);
    for (const layer of this.layers) {
      if (this.groups.has(layer.name)) {
        throw new Error(`architecture: layer ${layer.name} has the name of a group`);
      }
      for (const name of [...layer.mayImport, ...layer.mayImportInTests]) {
        if (!this.groups.has(name) && !this.layers.some((other) => other.name === name)) {
          throw new Error(`architecture: layer ${layer.name} may import unknown layer or group ${name}`);
        }
      }
    }
  }

  // active reports whether any layer has packages to check.
  get active(): boolean {
    return this.layers.some((layer) => layer.patterns.length > 0);
  }

  // relative returns a first-party path relative to the module root, or
  // undefined for a path outside the module.
  relative(path: string): string | undefined {
    if (path === this.module) {
      return ".";
    }
    return path.startsWith(`${this.module}/`) ? path.slice(this.module.length + 1) : undefined;
  }

  member(relative: string): Member | undefined {
    const segments = relative.split("/");
    for (const layer of this.layers) {
      for (const { segments: count, pattern } of layer.patterns) {
        const root = segments.slice(0, count).join("/");
        if (segments.length >= count && pattern.test(root)) {
          return { layer, root };
        }
      }
    }
    return undefined;
  }

  // forbidden describes what from must not import at path, or returns
  // undefined if the import is allowed.
  forbidden(from: Member, path: string, test: boolean): string | undefined {
    const allowed = test ? [...from.layer.mayImport, ...from.layer.mayImportInTests] : from.layer.mayImport;
    const relative = this.relative(path);
    if (relative === undefined) {
      return allowed.some((name) => this.groups.get(name)?.(path) === true) ? undefined : path;
    }
    // Strict mode reports an unclassified package itself, not its importers.
    const to = this.member(relative);
    if (to === undefined) {
      return undefined;
    }
    if (to.layer === from.layer) {
      return to.root === from.root || !from.layer.isolated ? undefined : describe(to);
    }
    return allowed.includes(to.layer.name) ? undefined : describe(to);
  }
}

function describe(member: Member): string {
  return `${member.layer.name} ${member.root}`;
}

// resolveLayers applies the configured layers to the preset's: a layer of
// the same name updates the preset's, and any other is added after them.
function resolveLayers(preset: string, layers: readonly ConfiguredLayer[]): ResolvedLayer[] {
  const base = preset === "" ? [] : presets[preset];
  if (base === undefined) {
    throw new Error(`architecture: unknown preset ${preset}; use one of ${Object.keys(presets).join(", ")}`);
  }
  const merged: ConfiguredLayer[] = base.map((layer) => ({ ...layer }));
  for (const layer of layers) {
    const index = merged.findIndex((other) => other.name === layer.name);
    if (index === -1) {
      merged.push({ ...layer });
    } else {
      merged[index] = { ...merged[index], ...layer };
    }
  }
  return merged.map((layer) => ({
    name: layer.name,
    patterns: (layer.packages ?? []).map((glob) => ({
      segments: glob.split("/").length,
      pattern: globToRegExp(glob, "/"),
    })),
    mayImport: [...(layer.mayImport ?? [])],
    mayImportInTests: [...(layer.mayImportInTests ?? [])],
    isolated: layer.isolated ?? false,
    message: layer.message ?? "",
  }));
}

const builtinGroups: ReadonlyMap<string, (path: string) => boolean> = new Map([
  ["std", (path: string) => isStandard(path) && !isInputOutput(path)],
  ["std-io", (path: string) => isStandard(path) && isInputOutput(path)],
  ["third-party", (path: string) => !isStandard(path)],
]);

function resolveGroups(groups: Pass<Config>["config"]["groups"]): Map<string, (path: string) => boolean> {
  const resolved = new Map(builtinGroups);
  resolved.set("libraries", () => false);
  for (const group of groups) {
    if (builtinGroups.has(group.name)) {
      throw new Error(`architecture: group ${group.name} is built in`);
    }
    resolved.set(group.name, (path) => group.packages.some((prefix) => within(path, prefix)));
  }
  return resolved;
}

// Standard library paths have no dot in their first element.
function isStandard(path: string): boolean {
  return !path.split("/")[0]!.includes(".");
}

// These packages, and the packages beneath them, reach outside the process.
// net/url and net/netip are value types, so only these parts of net count.
const inputOutput = ["database/sql", "io/ioutil", "log/syslog", "net/http", "net/rpc", "net/smtp", "os", "path/filepath", "plugin", "syscall"];

function isInputOutput(path: string): boolean {
  return path === "net" || inputOutput.some((prefix) => within(path, prefix));
}

// within reports whether path is prefix or a package beneath it.
function within(path: string, prefix: string): boolean {
  return path === prefix || path.startsWith(`${prefix}/`);
}

const anything = ["std", "std-io", "third-party"];
const pure = ["std", "libraries"];
const inward = "dependencies point inward: declare an interface for what the layer needs, and inject it from main";

const presets: Record<string, Layer[]> = {
  layered: [
    { name: "presentation", mayImport: ["application", "domain", "infrastructure", ...anything] },
    { name: "application", mayImport: ["domain", "infrastructure", ...anything] },
    { name: "domain", mayImport: ["infrastructure", ...anything] },
    { name: "infrastructure", mayImport: anything },
  ].map((layer) => ({ ...layer, message: "a layer imports only the layers beneath it" })),
  hexagonal: [
    {
      name: "domain",
      mayImport: ["shared", ...pure],
      mayImportInTests: anything,
      isolated: true,
      message: "declare an interface in the domain for what it needs, and inject the implementation from main",
    },
    {
      name: "shared",
      mayImport: pure,
      mayImportInTests: anything,
      message: "shared packages hold common types, and depend on no domain or adapter",
    },
    {
      name: "adapter",
      mayImport: ["domain", "shared", ...anything],
      isolated: true,
      message: "adapters reach each other only through a domain, or are wired together in main",
    },
  ],
  onion: [
    { name: "domain-model", mayImport: pure, mayImportInTests: anything, message: inward },
    { name: "domain-service", mayImport: ["domain-model", ...pure], mayImportInTests: anything, message: inward },
    {
      name: "application",
      mayImport: ["domain-model", "domain-service", ...pure],
      mayImportInTests: anything,
      message: inward,
    },
    {
      name: "adapter",
      mayImport: ["domain-model", "domain-service", "application", ...anything],
      isolated: true,
      message: "adapters reach each other only through an inner layer, or are wired together in main",
    },
  ],
  clean: [
    { name: "entity", mayImport: pure, mayImportInTests: anything, message: inward },
    { name: "use-case", mayImport: ["entity", ...pure], mayImportInTests: anything, message: inward },
    { name: "interface-adapter", mayImport: ["entity", "use-case", ...anything], message: inward },
    { name: "framework", mayImport: ["entity", "use-case", "interface-adapter", ...anything], message: inward },
  ],
  mvc: [
    { name: "model", mayImport: anything, message: "models know nothing of views or controllers" },
    { name: "view", mayImport: ["model", ...anything], message: "views render models, and know nothing of controllers" },
    { name: "controller", mayImport: ["model", "view", ...anything] },
  ],
  modular: [
    {
      name: "module",
      mayImport: ["shared", ...anything],
      isolated: true,
      message: "modules reach each other through interfaces wired together in main",
    },
    { name: "shared", mayImport: anything, message: "shared packages depend on no module" },
  ],
};
