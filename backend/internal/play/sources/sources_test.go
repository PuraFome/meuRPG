package sources

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	// The play protos, registered so that the walk below reads them.
	_ "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// TestEveryNamedSourcePairIsInTheTable fails when a message of the protos has a source key with a sibling name field that
// Fields does not list, or the table lists a pair that no longer exists.
func TestEveryNamedSourcePairIsInTheTable(t *testing.T) {
	t.Parallel()
	seen := map[protoreflect.FullName]bool{}
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		var walk func(ms protoreflect.MessageDescriptors)
		walk = func(ms protoreflect.MessageDescriptors) {
			for i := range ms.Len() {
				md := ms.Get(i)
				walk(md.Messages())
				checkPairs(t, md, seen)
			}
		}
		walk(fd.Messages())
		return true
	})
	for name := range Fields {
		if !seen[name] {
			t.Errorf("Fields lists %s, which has no such pair in the protos", name)
		}
	}
}

// checkPairs fails for a source key of md with a sibling name field that Fields does not list, and marks md in seen.
func checkPairs(t *testing.T, md protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) {
	t.Helper()
	fields := md.Fields()
	for j := range fields.Len() {
		k := fields.Get(j)
		n := string(k.Name())
		if k.Kind() != protoreflect.StringKind || k.IsList() || (n != "source_key" && !strings.HasSuffix(n, "treated_as_source")) {
			continue
		}
		want := n + "_name"
		if n == "source_key" {
			want = "source_name"
		}
		if fields.ByName(protoreflect.Name(want)) == nil {
			continue
		}
		seen[md.FullName()] = true
		if !slices.Contains(Fields[md.FullName()], Pair{k.Name(), protoreflect.Name(want)}) {
			t.Errorf("%s has %s with %s, which Fields does not list: no name would be filled", md.FullName(), n, want)
		}
	}
}
