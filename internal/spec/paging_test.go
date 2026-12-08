package spec

import "testing"

// T03: quando uma operação é paginável (SPEC-005-01).
func TestPageable(t *testing.T) {
	for _, c := range []struct {
		file, id string
		want     Paging
		ok       bool
	}{
		{"../../testdata/paginacao.yaml", "listRecipes", Paging{NextBody, "items"}, true},
		{"../../testdata/paginacao-30.yaml", "dcim_devices_list", Paging{NextBody, "results"}, true},
		{"../../testdata/paginacao.yaml", "listLista", Paging{NextLink, ""}, true},
		{"../../testdata/paginacao.yaml", "getHerdado", Paging{NextBody, "results"}, true},
		{"../../testdata/paginacao.yaml", "getCiclo", Paging{NextBody, "children"}, true},
		{"../../testdata/paginacao.yaml", "createRecipe", Paging{}, false},
		{"../../testdata/paginacao.yaml", "getDuas", Paging{}, false},
		{"../../testdata/paginacao.yaml", "getSemLista", Paging{}, false},
		{"../../testdata/paginacao.yaml", "listSimples", Paging{}, false},
		{"../../testdata/paginacao.yaml", "listNextObjeto", Paging{}, false},
		{"../../testdata/nomes.yaml", "listRecipes", Paging{}, false},
	} {
		doc, err := Load(c.file)
		if err != nil {
			t.Fatal(err)
		}
		o, err := Find(doc, c.id)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := Pageable(o)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %+v %v", c.id, got, ok)
		}
		line := PagingLine(o)
		if (line != "Paginável: não") != c.ok {
			t.Errorf("%s: %q", c.id, line)
		}
	}
}
