// Package generate is templatic's build step: it turns .templ files and client code into Go glue, TypeScript and a browser bundle.
//
// [Run] is the whole API for a one-off build. The templatic command and
// [github.com/nkapatos/templatic/cli] call it for "templatic generate" and for
// every rebuild of "templatic dev". Call it directly from a test or from your
// own build program when you need control the command line does not give.
//
// # What Run does
//
// Run works under [Options.Root] and stops at the first error. Outputs that
// were already written stay in place. The steps are:
//
//  1. Apply defaults, run each plugin's Setup and its [Builder.OnConfig]
//     hooks, then check the paths. Create [GenDir] and the dist directory,
//     refusing a directory that exists but was not made by templatic.
//  2. Find the .templ files under the root. The walk skips node_modules,
//     vendor, .git, dist, tc_gen and .templatic. Delete x_templ.go and
//     x_tc.go files whose x.templ is gone; a hand-written file with the
//     same name is left alone.
//  3. For each template file, take out the <script> and <style> of component
//     markup, write the Go output beside its source and write the generated
//     props helpers. Check that every package qualifier the glue uses is
//     imported or declared.
//  4. Type-check the module's packages with golang.org/x/tools/go/packages.
//  5. Write .templatic/commands.ts from the live.NewCommand calls found in
//     the program, so client code can call commands with their Go types.
//  6. Write each component's generated client module, props types and CSS
//     into .templatic/components, and each page's client entry into
//     .templatic/pages.
//  7. Copy the client runtime into .templatic/runtime and write
//     .templatic/tsconfig.json.
//  8. Run the [Builder.OnScan] hooks. With [Options.SkipBundle] the run ends
//     here.
//  9. Bundle with esbuild into the dist directory. The entries are the
//     runtime boot module, each page entry, client/app.ts if present, and each
//     client/modules/*.ts. [Builder.OnEntries] hooks may add more. Outputs get
//     content hashes in their names.
//  10. Write the manifest tc.json into the dist directory, after the
//     [Builder.OnManifest] hooks, then run the [Builder.OnDone] hooks.
//
// # What it writes
//
// Everything except the Go glue lives in
// [GenDir], ".templatic" under the root. It holds a marker file, the copied
// runtime, commands.ts, tsconfig.json, the generated component and page modules and, by
// default, the bundle in .templatic/dist ([DefaultDistDir]). The directory is
// meant to be gitignored and is safe to delete ("templatic clean" does it).
// Serve the dist directory under [DefaultAssetsBase], or whatever
// [Options.AssetsBase] says, and let the templatic package read tc.json.
//
// # Plugins
//
// A [Plugin] has a name and a Setup method that receives a [Builder]. Setup
// registers hooks; a Setup or hook error aborts the run and is reported with
// the plugin's name. Hooks run in plugin registration order, at these points:
//
//   - [Builder.OnConfig]: adjust [Options] before anything runs.
//   - [Builder.OnScan]: after the glue, TypeScript and runtime are written,
//     with the [Summary] so far.
//   - [Builder.OnEntries]: add or alter esbuild entries ([Entries.Add]).
//   - [Builder.ESBuild]: add a native esbuild plugin; [ESBuild] wraps one as
//     a [Plugin].
//   - [Builder.OnBuildOptions]: change the esbuild options last, before
//     [Options.Build].
//   - [Builder.OnManifest]: edit the [Manifest] before tc.json is written.
//   - [Builder.OnDone]: receive the [Result], everything the bundle produced.
//   - [Builder.Watch]: ask the dev loop to watch extra root-relative globs;
//     the globs come back in [Summary.Watch].
//
// This is a minimal plugin that records the build mode in tc.json:
//
//	type modePlugin struct{}
//
//	func (modePlugin) Name() string { return "mode-note" }
//
//	func (modePlugin) Setup(b *generate.Builder) error {
//		b.OnManifest(func(m *generate.Manifest) error {
//			if m.Meta == nil {
//				m.Meta = map[string]any{}
//			}
//			m.Meta["mode-note"] = m.Mode
//			return nil
//		})
//		return nil
//	}
//
// Pass it in [Options.Plugins], or give it to [github.com/nkapatos/templatic/cli.With]
// in an app build program. The first-party plugins live in
// [github.com/nkapatos/templatic/plugins/budget],
// [github.com/nkapatos/templatic/plugins/env] and
// [github.com/nkapatos/templatic/plugins/sri].
//
// # Usage
//
//	sum, err := generate.Run(generate.Options{
//		Root: ".",
//		Mode: generate.ModeDev,
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println(len(sum.Pages), "pages,", len(sum.Bundle), "bundle files")
//
// [Summary] lists the Go files emitted, the pages found, the runtime files
// copied, the bundle outputs and the manifest path.
package generate
