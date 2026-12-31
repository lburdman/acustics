package api_test

import "testing"

func TestZZProbe(t *testing.T) {
	for _, room := range []string{
		`"lx":1e200,"ly":1e-200,"lz":1e-200`,
		`"lx":1e150,"ly":1e-150,"lz":1`,
		`"lx":1e-4,"ly":1e-4,"lz":1e-4`,
		`"lx":1e-160,"ly":1e160,"lz":1e-4`,
		`"lx":1e100,"ly":1e100,"lz":1e100`,
		`"lx":1e-100,"ly":1e100,"lz":1e100`,
		`"lx":3,"ly":3,"lz":3,"temperatureC":1e308`,
	} {
		rec := post(t, "/api/analyze", `{"room":{`+room+`}}`)
		body := rec.Body.String()
		if len(body) > 250 {
			body = body[:250]
		}
		t.Log(room, rec.Code, body)
	}
}
