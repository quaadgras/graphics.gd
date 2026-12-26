package libdocs

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"

	"graphics.gd/internal/docgen"
)

// Process writes the documentation of the Go code at packagePath to the
// library_documentation.xml of its Godot project, at graphicsPath. The flags
// are those of go build that the code was built with.
func Process(packagePath, graphicsPath string, flags []string) error {
	pkgsDocs, err := parseDocumentation(packagePath, flags)
	if err != nil {
		return fmt.Errorf("failed to parse documentation from Go source: %w", err)
	}
	err = serializeDocs(pkgsDocs, filepath.Join(graphicsPath, "library_documentation.xml"))
	if err != nil {
		return fmt.Errorf("failed to serialize documentation: %w", err)
	}
	return nil
}

func serializeDocs(docs docgen.XML, outPath string) error {
	file, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("failed to create xml documentation file: %w", err)
	}
	defer file.Close()
	enc := xml.NewEncoder(file)
	enc.Indent("", "\t")
	if err := enc.Encode(docs); err != nil {
		return fmt.Errorf("failed to encode docs: %w", err)
	}
	return nil
}
