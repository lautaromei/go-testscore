package model

import "go/token"

// TestModel is the deterministic intermediate representation of a module's tests.
// It is the frontier between the static engine and any later (AI) stage: every
// field is derived from go/ast + go/types, never from source text, and the whole
// value marshals to canonical JSON (fixed field order, sorted slices).
type TestModel struct {
	Module   string     `json:"module"`
	Packages []PkgModel `json:"packages"` // sorted by PkgPath
	Matrix   Matrix     `json:"matrix"`   // distribution of tests over size x scope
}

// Matrix is the size x scope distribution of every test in the module: a fixed
// 3x3 count, never a map, so its JSON is canonical.
type Matrix struct {
	Small  ScopeRow `json:"small"`
	Medium ScopeRow `json:"medium"`
	Large  ScopeRow `json:"large"`
}

// ScopeRow holds the per-scope counts of one size band.
type ScopeRow struct {
	Narrow int `json:"narrow"`
	Medium int `json:"medium"`
	Broad  int `json:"broad"`
}

// Size and Scope band values.
const (
	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"

	ScopeNarrow = "narrow"
	ScopeMedium = "medium"
	ScopeBroad  = "broad"
)

// PkgModel holds the tests of a single analyzed test package variant.
type PkgModel struct {
	PkgPath  string     `json:"pkgPath"`  // path of the test package (e.g. foo_test)
	SUT      string     `json:"sut"`      // path of the system under test
	WhiteBox bool       `json:"whiteBox"` // tests live inside the SUT package
	Tests    []TestFunc `json:"tests"`    // sorted by Name
}

// TestFunc is one runnable test scope: either a top-level TestXxx with no
// subtests, or a single subtest closure (named Parent/subtest). A subtest
// inherits its parent's setup context, so its doubles and setup lines are those
// of the enclosing function plus its own body.
type TestFunc struct {
	Name     string      `json:"name"`     // TestXxx or TestXxx/subtest
	File     string      `json:"file"`     // relative to the module root
	Line     int         `json:"line"`     // 1-based line of the func or subtest call
	SetupLOC int         `json:"setupLOC"` // lines of setup before the first SUT call
	Caps     []string    `json:"caps"`     // capability names, canonical order
	Size     string      `json:"size"`     // small | medium | large, from caps
	Scope    string      `json:"scope"`    // narrow | medium | broad, from fixture composition
	CondSkip bool        `json:"condSkip"` // test may be skipped conditionally (phantom coverage)
	SkipKind string      `json:"skipKind"` // "" | short | platform | infra: worst class of conditional skip
	SUTCalls []SUTCall   `json:"sutCalls"` // sorted by Line, then Func
	Asserts  []Assert    `json:"asserts"`  // sorted by Line, then Origin
	Doubles  []DoubleUse `json:"doubles"`  // distinct double types, sorted by Pkg, Type
	// DeepEqualLines records each direct call to reflect.DeepEqual in the
	// test's own scope (not transitively through a helper), sorted ascending.
	// A comparison by full structural equality is brittle to unrelated
	// representation changes (an added field, a reordered slice); cmp.Diff or
	// a targeted field comparison degrades more gracefully.
	DeepEqualLines []int `json:"deepEqualLines"`

	// MockExpectations counts interaction expectations set up on a module double:
	// a call rooted on an IsDouble value whose result is immediately chained
	// (mock.EXPECT().Foo(), mock.On("Foo").Return(...)). Counting the chain root
	// separates expectation SETUP (builder pattern) from mock INVOCATION
	// (c := mock.Foo(), not chained), and keys on the structural IsDouble Fact
	// rather than any framework name, so gomock, testify/mock and any hand-rolled
	// builder-style double all count alike. It feeds the mock-usage dimension.
	MockExpectations int `json:"mockExpectations"`

	// MockLogicBlocks counts expectation closures that carry real logic rather
	// than a canned value: a func literal inside a mock chain (.Do, .DoAndReturn,
	// .Return(func...)) whose body branches, loops, or runs several statements.
	// This is the graver smell — a mock that reimplements production behavior
	// (casts, mutates its out-param, computes a result) duplicates the code under
	// test and rots with it — as opposed to a plain mock.EXPECT().Get().Return(v),
	// which just stubs. The mock-usage dimension weights these far above plain
	// expectations. A subset of MockExpectations by construction.
	MockLogicBlocks int `json:"mockLogicBlocks"`

	// Pos is the token position of the test or subtest, used by detectors to
	// report diagnostics. It is process-local and never serialized.
	Pos token.Pos `json:"-"`

	// MockLogicPos holds the token position of each logic-bearing mock closure
	// (len == MockLogicBlocks), so the mock-logic detector can report one
	// diagnostic per block at its real location. Process-local, never serialized.
	MockLogicPos []token.Pos `json:"-"`
}

// SUTCall records a call whose callee belongs to the system under test.
type SUTCall struct {
	Line int    `json:"line"`
	Func string `json:"func"` // name of the SUT function or method
}

// Assert records one assertion sink call classified by the origin of the value
// it verifies. Origin is one of: "sut-return", "double-state", "error-string",
// "literal", "unknown". "unknown" is a valid, non-guessed result.
type Assert struct {
	Line   int    `json:"line"`
	Origin string `json:"origin"`

	// Pos is the token position of the assertion call, used by detectors to
	// report diagnostics. It is process-local and never serialized.
	Pos token.Pos `json:"-"`
}

// DoubleUse records that a test wires in a test double of the given type. Spy is
// best-effort: a double may record interactions through an embedded helper the
// classifier cannot see, so a false Spy does not prove the double is a pure stub.
type DoubleUse struct {
	Pkg  string `json:"pkg"`  // package that owns the double type
	Type string `json:"type"` // double type name
	Spy  bool   `json:"spy"`
}

// Conditional-skip classes, ordered benign to suspect. A short or platform
// guard is a declared suite profile; an infra skip silently drops coverage when
// infrastructure is absent.
const (
	SkipShort    = "short"
	SkipPlatform = "platform"
	SkipInfra    = "infra"
)

// Assert origin values.
const (
	OriginSUTReturn   = "sut-return"
	OriginDoubleState = "double-state"
	OriginErrorString = "error-string"
	OriginLiteral     = "literal"
	OriginUnknown     = "unknown"
)
