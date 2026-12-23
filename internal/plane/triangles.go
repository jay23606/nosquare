package plane

// Triangles returns the constrained Delaunay triangulation of a simple ring as indices into it.
func (k *Kit) Triangles(r Ring) [][3]int { return k.triangulate(r) }
