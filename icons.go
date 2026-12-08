package alfakit

// ResolveIcon is the Lucide name the renderers draw for an icon: AlfaKit aliases and
// Heroicon names (`heroicon-o-user`) are mapped, `lucide-*` loses its prefix, any other name
// is kept (PHP Support\Icons::resolve()). Placeholder until port/layout-format ports the map.
func ResolveIcon(icon string) string { return icon }
