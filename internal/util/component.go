package util

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/datamodel/low"
	v3low "github.com/pb33f/libopenapi/datamodel/low/v3"
	"github.com/pb33f/libopenapi/index"
	"github.com/pb33f/libopenapi/orderedmap"
	"github.com/pb33f/libopenapi/utils"
)

type Components struct {
	Schemas         *orderedmap.Map[string, *yaml.Node] `json:"schemas,omitempty" yaml:"schemas,omitempty"`
	Responses       *orderedmap.Map[string, *yaml.Node] `json:"responses,omitempty" yaml:"responses,omitempty"`
	Parameters      *orderedmap.Map[string, *yaml.Node] `json:"parameters,omitempty" yaml:"parameters,omitempty"`
	Examples        *orderedmap.Map[string, *yaml.Node] `json:"examples,omitempty" yaml:"examples,omitempty"`
	RequestBodies   *orderedmap.Map[string, *yaml.Node] `json:"requestBodies,omitempty" yaml:"requestBodies,omitempty"`
	Headers         *orderedmap.Map[string, *yaml.Node] `json:"headers,omitempty" yaml:"headers,omitempty"`
	SecuritySchemes *orderedmap.Map[string, *yaml.Node] `json:"securitySchemes,omitempty" yaml:"securitySchemes,omitempty"`
	Links           *orderedmap.Map[string, *yaml.Node] `json:"links,omitempty" yaml:"links,omitempty"`
	Callbacks       *orderedmap.Map[string, *yaml.Node] `json:"callbacks,omitempty" yaml:"callbacks,omitempty"`
	Extensions      *orderedmap.Map[string, *yaml.Node] `json:"-" yaml:"-"`
}

func NewComponents() (c Components) {
	c = Components{
		Schemas:         orderedmap.New[string, *yaml.Node](),
		Responses:       orderedmap.New[string, *yaml.Node](),
		Parameters:      orderedmap.New[string, *yaml.Node](),
		Examples:        orderedmap.New[string, *yaml.Node](),
		RequestBodies:   orderedmap.New[string, *yaml.Node](),
		Headers:         orderedmap.New[string, *yaml.Node](),
		SecuritySchemes: orderedmap.New[string, *yaml.Node](),
		Links:           orderedmap.New[string, *yaml.Node](),
		Callbacks:       orderedmap.New[string, *yaml.Node](),
		Extensions:      orderedmap.New[string, *yaml.Node](),
	}
	return
}

func (c Components) CopyAndLocalizeComponents(docv3 *libopenapi.DocumentModel[v3.Document], renamer func(string) string) (err error) {
	return c.copyComponents(docv3, renamer, true)
}

func (c Components) CopyComponents(docv3 *libopenapi.DocumentModel[v3.Document], renamer func(string) string) (err error) {
	return c.copyComponents(docv3, renamer, false)
}

func (c Components) copyComponents(docv3 *libopenapi.DocumentModel[v3.Document], renamer func(string) string, localized bool) (err error) {
	indexes := append(docv3.Index.GetRolodex().GetIndexes(), docv3.Index)
	for _, idx := range indexes {
		for _, ref := range idx.GetRawReferencesSequenced() {
			exist, err := c.copyComponentNode(ref, renamer)
			if err != nil {
				return fmt.Errorf("fail to locate component: %w", err)
			}

			if !localized {
				continue
			}

			if !exist {
				if refExp := strings.Split(ref.FullDefinition, "#/"); len(refExp) == 2 &&
					(refExp[0] == ref.Index.GetSpecAbsolutePath() || refExp[0] == "") &&
					ref.Index == docv3.Index {
					// reference to root document. skip inline
					continue
				}

				ref.Node.Content = idx.GetMappedReferences()[ref.FullDefinition].Node.Content
				continue
			}

			LocalizeReference(ref, renamer)
		}
	}

	if docv3.Model.Components != nil && docv3.Model.Components.Extensions != nil {
		for m := range orderedmap.Iterate(context.Background(), docv3.Model.Components.Extensions) {
			c.Extensions.Set(m.Key(), m.Value())
		}
	}

	if err = c.copySecuritySchemes(docv3, docv3.Model.Security, renamer); err != nil {
		return err
	}
	if docv3.Model.Paths != nil {
		for path := range orderedmap.Iterate(context.Background(), docv3.Model.Paths.PathItems) {
			for operation := range orderedmap.Iterate(context.Background(), path.Value().GetOperations()) {
				if err = c.copySecuritySchemes(docv3, operation.Value().Security, renamer); err != nil {
					return err
				}
			}
		}
	}

	if !localized {
		return
	}

	return c.replaceRootNodes(docv3)
}

func (c Components) copySecuritySchemes(docv3 *libopenapi.DocumentModel[v3.Document], requirements []*base.SecurityRequirement, renamer func(string) string) error {
	for _, requirement := range requirements {
		if requirement == nil || requirement.Requirements == nil {
			continue
		}
		for name := range requirement.Requirements.KeysFromOldest() {
			ref := findSecurityScheme(docv3, name)
			if ref == nil {
				continue
			}
			name = ref.Name
			if renamer != nil {
				name = renamer(name)
			}
			c.SecuritySchemes.Set(name, ref.Node)
		}
	}
	return nil
}

func findSecurityScheme(docv3 *libopenapi.DocumentModel[v3.Document], name string) *index.Reference {
	definition := "#/components/securitySchemes/" + name
	indexes := append(docv3.Index.GetRolodex().GetIndexes(), docv3.Index)
	for _, idx := range indexes {
		if ref := idx.GetAllSecuritySchemes()[definition]; ref != nil {
			return ref
		}
	}
	return nil
}

func (c Components) copyComponentNode(src *index.Reference, renamer func(string) string) (exist bool, err error) {
	node, err := locateNode(src)
	if err != nil {
		return false, fmt.Errorf("fail to locate component: %w", err)
	}

	exist = true
	name := src.Name
	if renamer != nil {
		name = renamer(name)
	}
	switch {
	case strings.HasPrefix(src.Definition, "#/components/schemas/"):
		c.Schemas.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/parameters/"):
		c.Parameters.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/requestBodies/"):
		c.RequestBodies.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/headers/"):
		c.Headers.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/responses/"):
		c.Responses.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/securitySchemes/"):
		c.SecuritySchemes.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/examples/"):
		c.Examples.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/links/"):
		c.Links.Set(name, node)

	case strings.HasPrefix(src.Definition, "#/components/callbacks/"):
		c.Callbacks.Set(name, node)

	default:
		exist = false
	}

	return
}

func locateNode(ref *index.Reference) (node *yaml.Node, err error) {
	idx := ref.Index
	if r := getFromMap(idx.GetAllComponentSchemas(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllParameters(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllRequestBodies(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllResponses(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllSecuritySchemes(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllExamples(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllLinks(), ref.Definition); r != nil {
		return r.Node, nil
	}
	if r := getFromMap(idx.GetAllCallbacks(), ref.Definition); r != nil {
		return r.Node, nil
	}

	node, _, err = low.LocateRefNode(ref.Node, ref.Index)
	if err != nil {
		return nil, fmt.Errorf("fail to locate component: %w", err)
	}
	return
}

func (c Components) replaceRootNodes(docv3 *libopenapi.DocumentModel[v3.Document]) (err error) {
	y, err := c.toYamlNode()
	if err != nil {
		return fmt.Errorf("fail to convert components into `*node.Yaml`: %w", err)
	}

	rolodex := docv3.Index.GetRolodex()
	indexes := append(rolodex.GetIndexes(), rolodex.GetRootIndex())
	for _, idx := range append(indexes, rolodex.GetRootIndex()) {
		idx.GetRootNode().Content = y.Content
	}
	return
}

func (c Components) RenderAndReloadWith(doc libopenapi.Document) (b []byte, ndoc libopenapi.Document, docv3 *libopenapi.DocumentModel[v3.Document], err error) {
	docv3, err = doc.BuildV3Model()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fail to build v3 model: %w", err)
	}
	b, err = c.RenderWith(docv3)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fail to render doc: %w", err)
	}

	ndoc, err = libopenapi.NewDocumentWithConfiguration(b, doc.GetConfiguration())
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fail to parse new doc: %w", err)
	}
	docv3, err = ndoc.BuildV3Model()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("fail to build v3 model from new doc: %w", err)
	}

	return
}

func (c Components) RenderWith(docv3 *libopenapi.DocumentModel[v3.Document]) ([]byte, error) {
	comp, err := c.toYamlNode()
	if err != nil {
		return nil, fmt.Errorf("fail to encode stub-components to yaml: %w", err)
	}

	y, err := docv3.Model.MarshalYAML()
	if err != nil {
		return nil, fmt.Errorf("fail to marshal modified doc to yaml :%w", err)
	}
	root := y.(*yaml.Node)
	_, rootComp := utils.FindKeyNode(v3low.ComponentsLabel, root.Content)
	if rootComp == nil {
		root.Content = append(root.Content, comp.Content[0].Content...)
	} else {
		rootComp.Content = comp.Content[0].Content[1].Content
	}

	sortYAMLMaps(root)
	return yaml.Marshal(root)
}

func sortYAMLMaps(node *yaml.Node) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode {
		pairs := make([][2]*yaml.Node, 0, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			pairs = append(pairs, [2]*yaml.Node{node.Content[i], node.Content[i+1]})
		}
		sort.SliceStable(pairs, func(i, j int) bool {
			return pairs[i][0].Value < pairs[j][0].Value
		})
		node.Content = node.Content[:0]
		for _, pair := range pairs {
			node.Content = append(node.Content, pair[0], pair[1])
		}
	}
	for _, child := range node.Content {
		sortYAMLMaps(child)
	}
}

func (c Components) toYamlNode() (n *yaml.Node, err error) {
	m := orderedmap.New[string, any]()
	if c.Schemas.Len() != 0 {
		m.Set("schemas", c.Schemas)
	}
	if c.Responses.Len() != 0 {
		m.Set("responses", c.Responses)
	}
	if c.Parameters.Len() != 0 {
		m.Set("parameters", c.Parameters)
	}
	if c.Examples.Len() != 0 {
		m.Set("examples", c.Examples)
	}
	if c.RequestBodies.Len() != 0 {
		m.Set("requestBodies", c.RequestBodies)
	}
	if c.Headers.Len() != 0 {
		m.Set("headers", c.Headers)
	}
	if c.SecuritySchemes.Len() != 0 {
		m.Set("securitySchemes", c.SecuritySchemes)
	}
	if c.Links.Len() != 0 {
		m.Set("links", c.Links)
	}
	if c.Callbacks.Len() != 0 {
		m.Set("callbacks", c.Callbacks)
	}
	for item := range orderedmap.Iterate(context.Background(), c.Extensions) {
		m.Set(item.Key(), item.Value())
	}

	b, err := yaml.Marshal(map[string]interface{}{
		v3low.ComponentsLabel: m,
	})
	if err != nil {
		return nil, err
	}

	y := yaml.Node{}
	return &y, yaml.Unmarshal(b, &y)
}
