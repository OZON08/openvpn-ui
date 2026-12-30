package lib

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/validation"
)

// FieldMessages returns the first problem of each field, in the language of the user.
func FieldMessages(lang string, errors []*validation.Error) map[string]string {
	messages := make(map[string]string)
	for _, err := range errors {
		if _, ok := messages[err.Field]; ok {
			continue
		}
		switch err.Name {
		case "Required":
			messages[err.Field] = Translate(lang, "Please fill in this field.")
		case "Email":
			messages[err.Field] = Translate(lang, "Please enter a valid email address, for example name@example.org.")
		case "MinSize":
			messages[err.Field] = fmt.Sprintf(Translate(lang, "Please enter at least %d characters."), err.LimitValue)
		default:
			messages[err.Field] = Translate(lang, err.Message)
		}
	}
	return messages
}

// Dump any structure as json string
func Dump(obj interface{}) {
	result, _ := json.MarshalIndent(obj, "", "\t")
	logs.Debug(string(result))
}

// WritePrivateFile replaces a file that holds private keys. The owner-only mode is set
// before the content is written, also when the file already exists with a wider mode.
func WritePrivateFile(destPath string, text string) error {
	f, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0600); err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return err
}

// ConfSaveToFile saves the given text to the specified file path, replacing Windows-style line endings with Unix-style line endings.
func ConfSaveToFile(destPath string, text string) error {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	err := os.WriteFile(destPath, []byte(text), 0644)
	if err != nil {
		return fmt.Errorf("error writing file: %w", err)
	}
	return nil
}
