package flint

// StandardModules returns the baseline host-authenticated panel. Pass the
// result to NewWithModules and append modules contributing application resources.
func StandardModules() []Module {
	return []Module{Dashboard(), CRUD(), Sidebar(), Breadcrumbs(), Search()}
}
