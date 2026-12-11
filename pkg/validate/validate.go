// Package validate
package validate

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type ruleKind uint8

const (
	ruleRequired ruleKind = iota + 1
	ruleEmail
	rulePhone
	ruleHotelPhone
	ruleIdentifier
	ruleName
	ruleLogin
	rulePassword
	ruleText
	ruleWebURL
	ruleGT
	ruleLTE
	ruleOneOf
)

type rule struct {
	options []string
	num     float64
	intArg  int
	kind    ruleKind
}

type fieldSpec struct {
	index    []int
	valIdx   []int
	validIdx []int
	name     string
	rules    []rule
	nullable bool
}

type structSpec struct {
	nullableIndices [][]int
	fields          []fieldSpec
}

var specCache sync.Map

func Struct(v any) error {
	rv, spec := inspect(v)

	return validateStruct(rv, spec)
}

func Update(v any) error {
	rv, spec := inspect(v)

	hasValue := false
	for _, idx := range spec.nullableIndices {
		if rv.FieldByIndex(idx).Bool() {
			hasValue = true
			break
		}
	}

	if !hasValue {
		return Fields(FieldError{Field: "body", Code: CodeEmptyUpdate})
	}

	return validateStruct(rv, spec)
}

func inspect(v any) (reflect.Value, *structSpec) {
	rv := reflect.ValueOf(v)

	if rv.Kind() != reflect.Pointer || rv.IsNil() ||
		rv.Elem().Kind() != reflect.Struct {
		panic("validate: argument must be a non-nil pointer to struct")
	}

	elem := rv.Elem()

	return elem, getStructSpec(elem.Type())
}

func getStructSpec(t reflect.Type) *structSpec {
	if cached, ok := specCache.Load(t); ok {
		return cached.(*structSpec)
	}

	spec := compileStructSpec(t)
	actual, _ := specCache.LoadOrStore(t, spec)

	return actual.(*structSpec)
}

func compileStructSpec(t reflect.Type) *structSpec {
	spec := &structSpec{}

	for sf := range t.Fields() {
		if !sf.IsExported() {
			continue
		}

		valIdx, validIdx, isNullable := nullableShape(sf.Type)
		if isNullable {
			fullValidIdx := make([]int, 0, len(sf.Index)+len(validIdx))
			fullValidIdx = append(fullValidIdx, sf.Index...)
			fullValidIdx = append(fullValidIdx, validIdx...)
			spec.nullableIndices = append(spec.nullableIndices, fullValidIdx)
		}

		tag := sf.Tag.Get("validate")
		if tag == "" || tag == "-" {
			continue
		}

		fs := fieldSpec{
			index:    sf.Index,
			name:     fieldName(sf),
			nullable: isNullable,
			rules:    parseRules(tag),
		}

		if isNullable {
			fs.valIdx = valIdx
			fs.validIdx = validIdx
		}

		spec.fields = append(spec.fields, fs)
	}

	return spec
}

func nullableShape(t reflect.Type) (valIdx, validIdx []int, ok bool) {
	if t.Kind() != reflect.Struct {
		return nil, nil, false
	}

	vf, hasVal := t.FieldByName("Val")
	bf, hasValid := t.FieldByName("Valid")

	if !hasVal || !hasValid || !vf.IsExported() || !bf.IsExported() {
		return nil, nil, false
	}

	if bf.Type.Kind() != reflect.Bool {
		return nil, nil, false
	}

	return vf.Index, bf.Index, true
}

func fieldName(sf reflect.StructField) string {
	if jt := sf.Tag.Get("json"); jt != "" {
		name, _, _ := strings.Cut(jt, ",")
		if name != "" && name != "-" {
			return name
		}
	}

	return sf.Name
}

func parseRules(tag string) []rule {
	parts := strings.Split(tag, ",")
	rules := make([]rule, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		key, arg, hasArg := strings.Cut(part, "=")
		switch key {
		case "required":
			rules = append(rules, rule{kind: ruleRequired})
		case "email":
			rules = append(rules, rule{kind: ruleEmail})
		case "phone":
			rules = append(rules, rule{kind: rulePhone})
		case "hotel_phone":
			rules = append(rules, rule{kind: ruleHotelPhone})
		case "identifier":
			rules = append(rules, rule{kind: ruleIdentifier})
		case "name":
			rules = append(rules, rule{kind: ruleName})
		case "login":
			rules = append(rules, rule{kind: ruleLogin})
		case "password":
			rules = append(rules, rule{kind: rulePassword})
		case "text":
			if !hasArg {
				panic(
					fmt.Sprintf(
						"validate: rule %q requires length argument",
						part,
					),
				)
			}

			n, err := strconv.Atoi(arg)
			if err != nil || n <= 0 {
				panic(fmt.Sprintf("validate: invalid text length in %q", part))
			}

			rules = append(rules, rule{kind: ruleText, intArg: n})
		case "weburl":
			if !hasArg {
				panic(
					fmt.Sprintf(
						"validate: rule %q requires length argument",
						part,
					),
				)
			}

			n, err := strconv.Atoi(arg)
			if err != nil || n <= 0 {
				panic(
					fmt.Sprintf("validate: invalid weburl length in %q", part),
				)
			}

			rules = append(rules, rule{kind: ruleWebURL, intArg: n})
		case "gt":
			if !hasArg {
				panic(
					fmt.Sprintf(
						"validate: rule %q requires numeric argument",
						part,
					),
				)
			}

			n, err := strconv.ParseFloat(arg, 64)
			if err != nil {
				panic(fmt.Sprintf("validate: invalid gt argument in %q", part))
			}

			rules = append(rules, rule{kind: ruleGT, num: n})
		case "lte":
			if !hasArg {
				panic(
					fmt.Sprintf(
						"validate: rule %q requires numeric argument",
						part,
					),
				)
			}

			n, err := strconv.ParseFloat(arg, 64)
			if err != nil {
				panic(fmt.Sprintf("validate: invalid lte argument in %q", part))
			}

			rules = append(rules, rule{kind: ruleLTE, num: n})
		case "oneof":
			if !hasArg || arg == "" {
				panic(fmt.Sprintf("validate: rule %q requires options", part))
			}

			rules = append(
				rules,
				rule{kind: ruleOneOf, options: strings.Split(arg, "|")},
			)
		default:
			panic(fmt.Sprintf("validate: unknown rule %q", part))
		}
	}

	return rules
}

func validateStruct(rv reflect.Value, spec *structSpec) error {
	var errs []FieldError

	for _, fs := range spec.fields {
		fv := rv.FieldByIndex(fs.index)
		if fs.nullable {
			if !fv.FieldByIndex(fs.validIdx).Bool() {
				continue
			}

			fv = fv.FieldByIndex(fs.valIdx)
		}

		for _, r := range fs.rules {
			if fe := applyRule(fs.name, fv, r); fe != nil {
				errs = append(errs, *fe)
				break
			}
		}
	}

	if len(errs) > 0 {
		return &Error{Fields: errs}
	}

	return nil
}

func applyRule(field string, fv reflect.Value, r rule) *FieldError {
	switch r.kind {
	case ruleRequired:
		if fv.Kind() == reflect.String {
			trimmed := strings.TrimSpace(fv.String())
			if trimmed == "" {
				return &FieldError{Field: field, Code: CodeRequired}
			}

			if fv.CanSet() && trimmed != fv.String() {
				fv.SetString(trimmed)
			}

			return nil
		}

		if z, ok := reflect.TypeAssert[interface{ IsZero() bool }](fv); ok {
			if z.IsZero() {
				return &FieldError{Field: field, Code: CodeRequired}
			}

			return nil
		}

		if fv.IsZero() {
			return &FieldError{Field: field, Code: CodeRequired}
		}

		return nil
	case ruleEmail,
		rulePhone,
		ruleHotelPhone,
		ruleIdentifier,
		ruleName,
		ruleLogin,
		rulePassword,
		ruleText,
		ruleWebURL:
		return applyStringRule(field, fv, r)
	case ruleGT, ruleLTE:
		return applyNumericRule(field, fv, r)
	case ruleOneOf:
		s := strings.TrimSpace(fv.String())
		if !slices.Contains(r.options, s) {
			return &FieldError{Field: field, Code: CodeInvalidValue}
		}

		if fv.CanSet() && s != fv.String() {
			fv.SetString(s)
		}

		return nil
	default:
		return nil
	}
}

func applyStringRule(field string, fv reflect.Value, r rule) *FieldError {
	if fv.Kind() != reflect.String {
		panic(
			fmt.Sprintf("validate: string rule on non-string field %q", field),
		)
	}

	raw := fv.String()

	var (
		norm string
		fe   *FieldError
	)

	switch r.kind {
	case ruleEmail:
		norm, fe = Email(field, raw)
	case rulePhone:
		norm, fe = Phone(field, raw)
	case ruleHotelPhone:
		norm, fe = HotelPhone(field, raw)
	case ruleIdentifier:
		norm, fe = Identifier(field, raw)
	case ruleName:
		norm, fe = Name(field, raw)
	case ruleLogin:
		norm, fe = Login(field, raw)
	case rulePassword:
		return Password(field, raw)
	case ruleText:
		norm, fe = Text(field, raw, r.intArg)
	case ruleWebURL:
		norm, fe = WebURL(field, raw, r.intArg)
	}

	if fe != nil {
		return fe
	}

	if fv.CanSet() && norm != raw {
		fv.SetString(norm)
	}

	return nil
}

func applyNumericRule(field string, fv reflect.Value, r rule) *FieldError {
	var val float64
	switch fv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		val = float64(fv.Int())
	case reflect.Uint,
		reflect.Uint8,
		reflect.Uint16,
		reflect.Uint32,
		reflect.Uint64:
		val = float64(fv.Uint())
	case reflect.Float32, reflect.Float64:
		val = fv.Float()
	default:
		panic(
			fmt.Sprintf(
				"validate: numeric rule on non-numeric field %q",
				field,
			),
		)
	}

	switch r.kind {
	case ruleGT:
		if val <= r.num {
			return &FieldError{Field: field, Code: CodeTooSmall}
		}
	case ruleLTE:
		if val > r.num {
			return &FieldError{Field: field, Code: CodeTooLarge}
		}
	}
	return nil
}
