package handlers

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// writeJSON writes a JSON response
func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// getObjectID extracts an ObjectID from the URL path
func getObjectID(r *http.Request, name string) (primitive.ObjectID, error) {
	idStr := r.PathValue(name)
	return primitive.ObjectIDFromHex(idStr)
}

// isHTMX checks if the request is from HTMX
func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// decodeRequest decodes either JSON or form data into a struct.
// For JSON: uses standard json.Decoder.
// For form data: parses form and maps fields using "json" struct tags.
// This allows handlers to work with both HTMX form submissions and JSON API calls.
func decodeRequest(r *http.Request, dst any) error {
	contentType := r.Header.Get("Content-Type")

	// JSON request - use standard decoder
	if strings.HasPrefix(contentType, "application/json") {
		return json.NewDecoder(r.Body).Decode(dst)
	}

	// Form data - parse and map to struct fields
	if err := r.ParseForm(); err != nil {
		return err
	}

	return mapFormToStruct(r.PostForm, dst)
}

// mapFormToStruct maps url.Values to a struct using "json" tags as field names.
// Supports string fields and *string pointer fields.
func mapFormToStruct(form map[string][]string, dst any) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return nil
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return nil
	}

	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		fieldValue := v.Field(i)

		// Get the json tag name
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		// Handle "name,omitempty" format
		tagName := strings.Split(tag, ",")[0]

		// Get form value
		formValues, exists := form[tagName]
		if !exists || len(formValues) == 0 {
			continue
		}
		formVal := formValues[0]

		// Skip empty values for pointer fields (treat as "not provided")
		if formVal == "" && fieldValue.Kind() == reflect.Ptr {
			continue
		}

		// Set value based on field type
		switch fieldValue.Kind() {
		case reflect.String:
			fieldValue.SetString(formVal)
		case reflect.Ptr:
			if fieldValue.Type().Elem().Kind() == reflect.String {
				fieldValue.Set(reflect.ValueOf(&formVal))
			}
		}
	}

	return nil
}
