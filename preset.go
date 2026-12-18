package flint

// Shell supplies a dashboard, sidebar, breadcrumbs and navigation search
// followed by the application's modules. It requires no CRUD registrations,
// database tables or second login.
func Shell(modules ...Module) []Module {
	return append([]Module{Dashboard(), Sidebar(), Breadcrumbs(), Search()}, modules...)
}

// StandardModules returns the baseline host-authenticated panel. Pass the
// result to New and append modules contributing application resources.
func StandardModules() []Module {
	return []Module{Dashboard(), CRUD(), Sidebar(), Breadcrumbs(), Search()}
}
