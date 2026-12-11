// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/spf13/pflag"
)

// fieldSpec describes one Config field discovered by walkConfig, resolved from its
// struct tags. It is the single point where a field's config-file key, CLI flag, and
// environment variable are read, so the three consumers cannot drift apart.
type fieldSpec struct {
	// value is the field; addressable when walking a *Config.
	value reflect.Value
	// yaml is the full config-file key, dotted for nested structs; "" when unset.
	yaml string
	// flag is the CLI flag name; "" or "-" means none.
	flag string
	// env is the environment variable name; "" or "-" means none.
	env string
	// usage is the flag help and documentation text.
	usage string
	// group is the documentation section; "" excludes the field from the reference doc.
	group string
	// array registers a []string as pflag StringArray (no comma split) rather than StringSlice.
	array bool
	// manual marks a flag registered outside the generic walker.
	manual bool
}

// isNestedConfig reports whether t is one of the struct-valued Config fields the walker
// recurses into. Any other struct field (Internal, the Instrumentation CRD type,
// []corev1.EnvVar) is treated as an opaque leaf and skipped by the flag/env consumers.
func isNestedConfig(t reflect.Type) bool {
	switch t {
	case reflect.TypeFor[TLSConfig](), reflect.TypeFor[ZapConfig]():
		return true
	}
	return false
}

// supportedKind reports whether the walker can bind a field of this value's kind to a
// CLI flag or environment variable.
func supportedKind(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int32:
		return true
	case reflect.Slice:
		switch v.Type().Elem().Kind() {
		case reflect.String, reflect.Int32:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

// walkConfig visits every leaf field of a Config struct value, recursing into the
// nested config structs and carrying the dotted yaml prefix so nested keys (e.g.
// tls.minversion) can be reconstructed for documentation.
func walkConfig(v reflect.Value, prefix string, visit func(fieldSpec)) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		ft := t.Field(i)
		fv := v.Field(i)
		key := yamlName(ft)
		if isNestedConfig(ft.Type) {
			np := prefix
			if key != "" {
				np = key + "."
			}
			walkConfig(fv, np, visit)
			continue
		}
		fullYAML := ""
		if key != "" {
			fullYAML = prefix + key
		}
		flagType := ft.Tag.Get("flagtype")
		visit(fieldSpec{
			value:  fv,
			yaml:   fullYAML,
			flag:   active(ft.Tag.Get("flag")),
			env:    active(ft.Tag.Get("env")),
			usage:  ft.Tag.Get("usage"),
			group:  ft.Tag.Get("group"),
			array:  flagType == "array",
			manual: flagType == "manual",
		})
	}
}

// yamlName returns the config-file key for a field: the yaml tag when present, or the
// lowercased field name otherwise. It returns "" for fields excluded from the config
// file (yaml:"-").
func yamlName(ft reflect.StructField) string {
	tag, ok := ft.Tag.Lookup("yaml")
	if !ok {
		return strings.ToLower(ft.Name)
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "-" {
		return ""
	}
	return name
}

// active normalizes a flag/env tag value: an empty tag or "-" means the mechanism is
// not used for the field.
func active(tag string) string {
	if tag == "-" {
		return ""
	}
	return tag
}

// registerFlags registers a pflag for every field carrying a flag tag, reading the
// default value from the provided (defaulted) Config. Fields marked manual are left for
// their caller to register. It returns an error when a flagged field has a type the
// walker cannot bind, so an unsupported field fails loudly at startup.
func registerFlags(f *pflag.FlagSet, defaults Config) error {
	var err error
	walkConfig(reflect.ValueOf(defaults), "", func(fs fieldSpec) {
		if err != nil || fs.flag == "" || fs.manual {
			return
		}
		switch fs.value.Kind() {
		case reflect.String:
			f.String(fs.flag, fs.value.String(), fs.usage)
		case reflect.Bool:
			f.Bool(fs.flag, fs.value.Bool(), fs.usage)
		case reflect.Int:
			f.Int(fs.flag, int(fs.value.Int()), fs.usage)
		case reflect.Int32:
			v, ok := reflect.TypeAssert[int32](fs.value)
			if !ok {
				err = fmt.Errorf("flag %q: cannot assert field type %s to int32", fs.flag, fs.value.Type())
				return
			}
			f.Int32(fs.flag, v, fs.usage)
		case reflect.Slice:
			switch fs.value.Type().Elem().Kind() {
			case reflect.String:
				def, ok := reflect.TypeAssert[[]string](fs.value)
				if !ok {
					err = fmt.Errorf("flag %q: cannot assert field type %s to []string", fs.flag, fs.value.Type())
					return
				}
				def = append([]string(nil), def...)
				if fs.array {
					f.StringArray(fs.flag, def, fs.usage)
				} else {
					f.StringSlice(fs.flag, def, fs.usage)
				}
			case reflect.Int32:
				def, ok := reflect.TypeAssert[[]int32](fs.value)
				if !ok {
					err = fmt.Errorf("flag %q: cannot assert field type %s to []int32", fs.flag, fs.value.Type())
					return
				}
				def = append([]int32(nil), def...)
				f.Int32Slice(fs.flag, def, fs.usage)
			default:
				err = fmt.Errorf("flag %q: unsupported field type %s", fs.flag, fs.value.Type())
			}
		default:
			err = fmt.Errorf("flag %q: unsupported field type %s", fs.flag, fs.value.Type())
		}
	})
	return err
}

// applyFlags copies every changed flag value back into the matching Config field.
func applyFlags(cfg *Config, f *pflag.FlagSet) error {
	byFlag := map[string]reflect.Value{}
	walkConfig(reflect.ValueOf(cfg).Elem(), "", func(fs fieldSpec) {
		if fs.flag != "" && !fs.manual {
			byFlag[fs.flag] = fs.value
		}
	})
	var errs []error
	f.Visit(func(fl *pflag.Flag) {
		fv, ok := byFlag[fl.Name]
		if !ok {
			return
		}
		switch fl.Value.Type() {
		case "string":
			fv.SetString(fl.Value.String())
		case "bool":
			b, err := strconv.ParseBool(fl.Value.String())
			if err != nil {
				errs = append(errs, fmt.Errorf("flag %q: %w", fl.Name, err))
				return
			}
			fv.SetBool(b)
		case "int", "int32":
			n, err := strconv.ParseInt(fl.Value.String(), 10, fv.Type().Bits())
			if err != nil {
				errs = append(errs, fmt.Errorf("flag %q: %w", fl.Name, err))
				return
			}
			fv.SetInt(n)
		case "stringArray", "stringSlice":
			sv, ok := fl.Value.(pflag.SliceValue)
			if !ok {
				errs = append(errs, fmt.Errorf("flag %q: expected pflag.SliceValue", fl.Name))
				return
			}
			fv.Set(reflect.ValueOf(sv.GetSlice()))
		case "int32Slice":
			values, err := f.GetInt32Slice(fl.Name)
			if err != nil {
				errs = append(errs, fmt.Errorf("flag %q: %w", fl.Name, err))
				return
			}
			fv.Set(reflect.ValueOf(values))
		default:
			errs = append(errs, fmt.Errorf("flag %q: unsupported flag type %s", fl.Name, fl.Value.Type()))
		}
	})
	return errors.Join(errs...)
}

// applyEnv overlays environment variables onto the Config for every field carrying an
// env tag.
func applyEnv(cfg *Config, lookupEnv func(string) (string, bool)) error {
	var errs []error
	walkConfig(reflect.ValueOf(cfg).Elem(), "", func(fs fieldSpec) {
		if fs.env == "" {
			return
		}
		v, ok := lookupEnv(fs.env)
		if !ok {
			return
		}
		switch fs.value.Kind() {
		case reflect.String:
			fs.value.SetString(v)
		case reflect.Bool:
			b, perr := strconv.ParseBool(v)
			if perr != nil {
				errs = append(errs, envVarError(fs.env, v, perr))
				return
			}
			fs.value.SetBool(b)
		case reflect.Int:
			n, perr := strconv.Atoi(v)
			if perr != nil {
				errs = append(errs, envVarError(fs.env, v, perr))
				return
			}
			fs.value.SetInt(int64(n))
		case reflect.Int32:
			n, perr := strconv.ParseInt(v, 10, 32)
			if perr != nil {
				errs = append(errs, envVarError(fs.env, v, perr))
				return
			}
			fs.value.SetInt(n)
		case reflect.Slice:
			switch fs.value.Type().Elem().Kind() {
			case reflect.String:
				fs.value.Set(reflect.ValueOf(strings.Split(v, ",")))
			case reflect.Int32:
				values, perr := parseInt32List(v)
				if perr != nil {
					errs = append(errs, envVarError(fs.env, v, perr))
					return
				}
				fs.value.Set(reflect.ValueOf(values))
			default:
				errs = append(errs, fmt.Errorf("env %q: unsupported field type %s", fs.env, fs.value.Type()))
			}
		default:
			errs = append(errs, fmt.Errorf("env %q: unsupported field type %s", fs.env, fs.value.Type()))
		}
	})
	return errors.Join(errs...)
}

// parseInt32List always parses a comma-separated list of 32-bit integers.
func parseInt32List(v string) ([]int32, error) {
	var values []int32
	for s := range strings.SplitSeq(v, ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		if err != nil {
			return nil, err
		}
		values = append(values, int32(n))
	}
	return values, nil
}

// envVarError wraps a parse failure with the environment variable and value that caused it.
func envVarError(name, value string, err error) error {
	return fmt.Errorf("invalid value %q for %s: %w", value, name, err)
}

// DocField is a documentation view of one configurable field, used by the config-docs
// generator. It is produced from the same tags that drive the runtime consumers.
// issue: https://github.com/open-telemetry/opentelemetry-operator/issues/3565
type DocField struct {
	Group   string
	YAML    string
	Flag    string
	Env     string
	Default string
	Usage   string
}

// DocFields returns the documentable fields.
func DocFields() []DocField {
	var out []DocField
	walkConfig(reflect.ValueOf(New()), "", func(fs fieldSpec) {
		if fs.group == "" {
			return
		}
		def := defaultString(fs.value)
		if fs.manual {
			def = ""
		}
		out = append(out, DocField{
			Group:   fs.group,
			YAML:    fs.yaml,
			Flag:    fs.flag,
			Env:     fs.env,
			Default: def,
			Usage:   fs.usage,
		})
	})
	return out
}

func defaultString(v reflect.Value) string {
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Slice:
		values := make([]string, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			values = append(values, defaultString(v.Index(i)))
		}
		return strings.Join(values, ",")
	default:
		return ""
	}
}
