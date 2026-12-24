package java

import (
	"context"
	stdxml "encoding/xml"
	"fmt"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
	"io"
	"regexp"
	"strings"

	"github.com/winezer0/opensca/v3/opensca/logs"
	"github.com/winezer0/opensca/v3/opensca/model"
	"github.com/winezer0/opensca/v3/opensca/sca/java/xml"
)

// Pom pom信息
type Pom struct {
	Diagnostics []inventory.Diagnostic `xml:"-"`
	PomDependency
	Parent               PomDependency    `xml:"parent"`
	Properties           PomProperties    `xml:"properties"`
	DependencyManagement []*PomDependency `xml:"dependencyManagement>dependencies>dependency"`
	Dependencies         []*PomDependency `xml:"dependencies>dependency"`
	Modules              []string         `xml:"modules>module"`
	Repositories         []Repository     `xml:"repositories>repository"`
	Mirrors              []Repository     `xml:"mirrors>mirror"`
	Licenses             []string         `xml:"licenses>license>name"`
	Profiles             []Pom            `xml:"profiles>profile"`
	ID                   string           `xml:"id"`
	Activation           Activation       `xml:"activation"`
	Issues               []string         `xml:"-"`
	deferredConditions   []mavenversion.ActivationCondition
	defaultSuppression   [][]mavenversion.ActivationCondition
	rawVersion           string
	activeProfileIDs     map[string]bool
	// 当前pom对应的文件信息
	File *model.File `xml:"-" json:"-"`
}

// PomDependency pom依赖
type PomDependency struct {
	ArtifactId          string `xml:"artifactId"`
	GroupId             string `xml:"groupId"`
	Version             string `xml:"version"`
	Type                string `xml:"type"`
	Scope               string `xml:"scope"`
	Classifier          string `xml:"classifier"`
	RelativePath        string `xml:"relativePath"`
	Optional            bool   `xml:"optional"`
	optionalDeclared    bool
	declaredScope       string
	declarationVersion  string
	declarationKnown    bool
	declarationEvidence []inventory.Reference
	managementEvidence  []inventory.Reference
	Exclusions          []*PomDependency `xml:"exclusions>exclusion"`
	// 定义当前依赖的pom
	Define *Pom `xml:"-"`
	// 当前依赖引用的属性
	RefProperty *Property `xml:"-"`
	// 定义当前依赖标签位置起始行号
	Start int `xml:",start"`
	// 定义当前依赖标签位置结束行号
	End int `xml:",end"`
}

// Property pom属性
type Property struct {
	conditional *mavenversion.ConditionalProperty[*Property]
	// 属性名
	Key string
	// 属性值
	Value string
	// 定义当前属性的pom
	Define *Pom
	// 定义当前属性标签位置起始行号
	Start int
	// 定义当前属性标签位置结束行号
	End int
}

// PomProperties pom属性集合
type PomProperties map[string]*Property

func (pp *PomProperties) UnmarshalXML(d *xml.Decoder, s xml.StartElement) error {
	*pp = PomProperties{}
	for {
		e := struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
			Start   int    `xml:",start"`
			End     int    `xml:",end"`
		}{}
		err := d.Decode(&e)
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		(*pp)[e.XMLName.Local] = &Property{
			Key:   e.XMLName.Local,
			Value: e.Value,
			Start: e.Start,
			End:   e.End,
		}
	}
	return nil
}

// NeedExclusion 判断是否是当前依赖需要排除的子依赖
func (pd PomDependency) NeedExclusion(dep PomDependency) bool {
	check := func(s1, s2 string) bool {
		return s1 == "" || s1 == "*" || s1 == s2
	}
	for _, e := range pd.Exclusions {
		if check(e.GroupId, dep.GroupId) &&
			check(e.ArtifactId, dep.ArtifactId) &&
			check(e.Version, dep.Version) {
			return true
		}
	}
	return false
}

// GAV is groupId:artifactId:version
func (pd PomDependency) GAV() string {
	return fmt.Sprintf("%s:%s:%s", pd.GroupId, pd.ArtifactId, pd.Version)
}

// Index2 is groupId:artifactId:classifier:type
func (pd PomDependency) Index2() string {
	pd.applyArtifactDefaults()
	if pd.Type == mavenTypeJar {
		pd.Type = ""
	}
	return fmt.Sprintf("%s:%s:%s:%s", pd.GroupId, pd.ArtifactId, pd.Classifier, pd.Type)
}

// Index3 is groupId:artifactId:classifier:type:version
func (pd PomDependency) Index3() string {
	return fmt.Sprintf("%s:%s", pd.Index2(), pd.Version)
}

// Index4 is groupId:artifactId:classifier:type:version:scope
func (pd PomDependency) Index4() string {
	return fmt.Sprintf("%s:%s", pd.Index3(), pd.Scope)
}

// ReadPom 读取pom信息
func ReadPom(ctx context.Context, reader io.Reader) *Pom {
	return ReadPomAt(ctx, reader, "")
}

func ReadPomAt(ctx context.Context, reader io.Reader, filename string) *Pom {

	data, err := io.ReadAll(reader)
	if err != nil {
		logs.From(ctx).Warn(err)
		return nil
	}

	data = regexp.MustCompile(`xml version="1.0" encoding="\S+"`).ReplaceAll(data, []byte(`xml version="1.0" encoding="UTF-8"`))
	p := &Pom{Properties: PomProperties{}}
	if err := xml.Unmarshal(data, &p); err != nil || p.ArtifactId == "" {
		return nil
	}
	evidencePath := filename
	if evidencePath == "" {
		evidencePath = p.GAV()
	}
	javaEvidence, candidates := mavenversion.JavaDeclarations(data, evidencePath)
	p.Diagnostics = append(p.Diagnostics, javaEvidence...)
	if scenario := mavenversion.ScenarioFrom(ctx); scenario != nil {
		scenario.Candidates(candidates)
	}
	if filename != "" {
		p.File = model.NewFile(filename, filename)
	}
	var fields mavenFieldPresence
	if stdxml.Unmarshal(data, &fields) == nil {
		fields.apply(p)
	}
	var presence struct {
		Parent *struct {
			RelativePath *string `xml:"relativePath"`
		} `xml:"parent"`
	}
	if stdxml.Unmarshal(data, &presence) == nil && presence.Parent != nil && presence.Parent.RelativePath == nil {
		p.Parent.RelativePath = "../pom.xml"
	}
	p.applyProfiles(ctx)
	p.rawVersion = p.Version

	trimSpace(&p.Parent)
	trimSpace(&p.PomDependency)

	if p.GroupId == "" {
		p.GroupId = p.Parent.GroupId
	}
	if p.Version == "" {
		p.Version = p.Parent.Version
	}

	p.Parent.Define = p
	for _, v := range p.Properties {
		v.Define = p
	}
	for _, d := range p.DependencyManagement {
		d.Define = p
	}
	for _, d := range p.Dependencies {
		trimSpace(d)
		d.declarationVersion, d.declarationKnown = d.Version, true
		d.Define = p
	}

	// 添加内置属性
	p.Properties["project.groupId"] = &Property{Key: "project.groupId", Value: p.GroupId}
	p.Properties["groupId"] = &Property{Key: "groupId", Value: p.GroupId}
	p.Properties["pom.groupId"] = &Property{Key: "pom.groupId", Value: p.GroupId}
	p.Properties["project.parent.groupId"] = &Property{Key: "project.parent.groupId", Value: p.Parent.GroupId}
	p.Properties["parent.groupId"] = &Property{Key: "parent.groupId", Value: p.Parent.GroupId}
	p.Properties["project.version"] = &Property{Key: "project.version", Value: p.Version}
	p.Properties["version"] = &Property{Key: "version", Value: p.Version}
	p.Properties["pom.version"] = &Property{Key: "pom.version", Value: p.Version}
	p.Properties["project.parent.version"] = &Property{Key: "project.parent.version", Value: p.Parent.Version}
	p.Properties["pom.parent.version"] = &Property{Key: "pom.parent.version", Value: p.Parent.Version}
	p.Properties["parent.version"] = &Property{Key: "parent.version", Value: p.Parent.Version}
	// Preserve declarations until shared endpoint selection.

	// 存在厂商和组件相同的依赖时保留最后声明的
	depSet := map[string]bool{}
	for i := len(p.Dependencies) - 1; i >= 0; i-- {
		if depSet[p.Dependencies[i].Index2()] {
			p.Dependencies = append(p.Dependencies[:i], p.Dependencies[i+1:]...)
		} else {
			depSet[p.Dependencies[i].Index2()] = true
		}
	}

	return p
}

// Update 使用pom信息更新当前依赖中使用的属性
func (p *Pom) Update(dep *PomDependency) {
	p.updateDependencyIdentity(dep)
	dep.Scope, _ = p.update(dep.Scope)
	dep.RelativePath, _ = p.update(dep.RelativePath)
	for _, exclusion := range dep.Exclusions {
		p.updateDependencyIdentity(exclusion)
		exclusion.Version, _ = p.update(exclusion.Version)
	}
	// RefProperty describes the version source. Identity interpolation must not
	// replace it with an artifact/classifier property location.
	var ref *Property
	dep.Version, ref = p.update(dep.Version)
	if ref != nil {
		dep.RefProperty = ref
	}
}

func (p *Pom) updateDependencyIdentity(dep *PomDependency) {
	dep.GroupId, _ = p.update(dep.GroupId)
	dep.ArtifactId, _ = p.update(dep.ArtifactId)
	dep.Type, _ = p.update(dep.Type)
	dep.Classifier, _ = p.update(dep.Classifier)
}

var propertyReg = regexp.MustCompile(`\$\{[^{}]*\}`)

// update 使用pom信息更新字符串中使用的属性
// val: 更新后的字符串
// ref: 更新后最终应用的属性信息
func (p *Pom) update(value string) (val string, ref *Property) {
	state := mavenInterpolation{visiting: map[string]bool{}, remaining: maxMavenPropertyExpansions, bytes: maxMavenPropertyBytes}
	val, ref = p.interpolate(value, &state)
	return
}

const (
	maxMavenPropertyDepth      = 64
	maxMavenPropertyExpansions = 1024
	maxMavenPropertyBytes      = 1 << 20
)

type mavenInterpolation struct {
	visiting  map[string]bool
	remaining int
	bytes     int
}

func (p *Pom) interpolate(value string, state *mavenInterpolation) (string, *Property) {
	var ref *Property
	result := propertyReg.ReplaceAllStringFunc(value, func(expression string) string {
		key := expression[2 : len(expression)-1]
		property := p.Properties[key]
		definition := property
		for property != nil && property.conditional != nil {
			property = property.conditional.Read()
		}
		if property != nil && property.Define == nil && definition != nil {
			item := *property
			item.Define = definition.Define
			property = &item
		}
		if property == nil || state.visiting[key] || len(state.visiting) >= maxMavenPropertyDepth || state.remaining <= 0 {
			return expression
		}
		state.remaining--
		state.visiting[key] = true
		resolved, nested := p.interpolate(property.Value, state)
		delete(state.visiting, key)
		if len(resolved) > state.bytes {
			return expression
		}
		state.bytes -= len(resolved)
		ref = property
		if nested != nil {
			ref = nested
		}
		return resolved
	})
	return result, ref
}

var reg = regexp.MustCompile(`\s`)

// trimSpace 清除空白字符
func trimSpace(p *PomDependency) {
	if p == nil {
		return
	}
	trim := func(s string) string {
		return reg.ReplaceAllString(s, "")
	}
	p.GroupId = trim(p.GroupId)
	p.ArtifactId = trim(p.ArtifactId)
	p.Version = trim(p.Version)
	p.Scope = trim(p.Scope)
	p.Classifier = trim(p.Classifier)
	p.Type = trim(p.Type)
}

// Check 检查是否是合法maven依赖
func (dep PomDependency) Check() bool {
	return !(dep.ArtifactId == "" || dep.GroupId == "" || dep.Version == "" || strings.Contains(dep.GAV(), "$"))
}

// ImportPath 引入路径
func (dep PomDependency) ImportPath() []PomDependency {
	paths := []PomDependency{dep}
	pom := dep.Define
	pomset := map[*Pom]bool{}
	for pom != nil {
		if pomset[pom] {
			break
		}
		pomset[pom] = true
		paths = append(paths, pom.PomDependency)
		pom = pom.Define
	}
	return paths
}

// ImportPathStack 引入路径栈
func (dep PomDependency) ImportPathStack() string {
	var importPaths []string
	paths := dep.ImportPath()
	for i, d := range paths {
		importPath := fmt.Sprintf("[%s]", d.Index4())
		if i > 0 {
			pre := paths[i-1]
			importPath += fmt.Sprintf("(line:%d-%d)", pre.Start, pre.End)
		}
		if d.RefProperty != nil {
			if d.RefProperty.Define != nil {
				importPath += fmt.Sprintf("#[%s](line:%d)", d.RefProperty.Define.Index4(), d.RefProperty.Start)
			}
			importPath += fmt.Sprintf("${%s}=%s", d.RefProperty.Key, d.RefProperty.Value)
		}
		importPaths = append(importPaths, importPath)
	}
	return strings.Join(importPaths, "<=")
}
