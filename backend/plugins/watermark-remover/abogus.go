package main

import (
	"crypto/rc4"
	"encoding/hex"
	"math/rand"
	"time"
)

// ===================== 纯 Go SM3（国密哈希，零外部依赖） =====================

func sm3Sum(msg []byte) []byte {
	v := [8]uint32{0x7380166F, 0x4914B2B9, 0x172442D7, 0xDA8A0600,
		0xA96F30BC, 0x163138AA, 0xE38DEE4D, 0xB0FB0E4E}
	rotl := func(x, n uint32) uint32 {
		n &= 31
		return (x << n) | (x >> (32 - n))
	}
	t := func(j int) uint32 {
		if j < 16 {
			return 0x79CC4519
		}
		return 0x7A879D8A
	}
	ff := func(j int, x, y, z uint32) uint32 {
		if j < 16 {
			return x ^ y ^ z
		}
		return (x & y) | (x & z) | (y & z)
	}
	gg := func(j int, x, y, z uint32) uint32 {
		if j < 16 {
			return x ^ y ^ z
		}
		return (x & y) | (^x & z)
	}
	p0 := func(x uint32) uint32 { return x ^ rotl(x, 9) ^ rotl(x, 17) }
	p1 := func(x uint32) uint32 { return x ^ rotl(x, 15) ^ rotl(x, 23) }

	l := uint64(len(msg) * 8)
	m := append([]byte{}, msg...)
	m = append(m, 0x80)
	for len(m)%64 != 56 {
		m = append(m, 0)
	}
	for i := 7; i >= 0; i-- {
		m = append(m, byte(l>>(8*uint(i))))
	}
	for i := 0; i < len(m); i += 64 {
		var w [68]uint32
		for j := 0; j < 16; j++ {
			w[j] = uint32(m[i+4*j])<<24 | uint32(m[i+4*j+1])<<16 | uint32(m[i+4*j+2])<<8 | uint32(m[i+4*j+3])
		}
		for j := 16; j < 68; j++ {
			w[j] = p1(w[j-16]^w[j-9]^rotl(w[j-3], 15)) ^ rotl(w[j-13], 7) ^ w[j-6]
		}
		var w1 [64]uint32
		for j := 0; j < 64; j++ {
			w1[j] = w[j] ^ w[j+4]
		}
		a, b, c, d, e, f, g, h := v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]
		for j := 0; j < 64; j++ {
			ss1 := rotl(rotl(a, 12)+e+rotl(t(j), uint32(j)), 7)
			ss2 := ss1 ^ rotl(a, 12)
			tt1 := ff(j, a, b, c) + d + ss2 + w1[j]
			tt2 := gg(j, e, f, g) + h + ss1 + w[j]
			d, c, b, a = c, rotl(b, 9), a, tt1
			h, g, f, e = g, rotl(f, 19), e, p0(tt2)
		}
		v[0] ^= a
		v[1] ^= b
		v[2] ^= c
		v[3] ^= d
		v[4] ^= e
		v[5] ^= f
		v[6] ^= g
		v[7] ^= h
	}
	out := make([]byte, 32)
	for i := 0; i < 8; i++ {
		out[4*i] = byte(v[i] >> 24)
		out[4*i+1] = byte(v[i] >> 16)
		out[4*i+2] = byte(v[i] >> 8)
		out[4*i+3] = byte(v[i])
	}
	return out
}

func sm3Hex(data []byte) string { return hex.EncodeToString(sm3Sum(data)) }

// ===================== A-Bogus 签名（对应参考项目 abogus.py） =====================

var (
	aBogusEndStr  = "cus"
	aBogusBrowser = "1536|742|1536|864|0|0|0|0|1536|864|1536|864|1536|742|24|24|MacIntel"
	aBogusRegInit = []int{1937774191, 1226093241, 388252375, 3666478592,
		2842636476, 372324522, 3817729613, 2969243214}
	aBogusS4 = "Dkdpgh2ZmsQB80/MfvV36XI1R45-WUAlEixNLwoqYTOPuzKFjJnry79HbGcaStCe"
	aBogusUACode = []int{76, 98, 15, 131, 97, 245, 224, 133, 122, 199,
		241, 166, 79, 34, 90, 191, 128, 126, 122, 98,
		66, 11, 14, 40, 49, 110, 110, 173, 67, 96, 138, 252}
)

type ABogus struct {
	uaCode      []int
	browser     string
	browserLen  int
	browserCode []int
}

func NewABogus() *ABogus {
	browser := aBogusBrowser
	return &ABogus{
		uaCode:      append([]int{}, aBogusUACode...),
		browser:     browser,
		browserLen:  len(browser),
		browserCode: charCodeAt(browser),
	}
}

func charCodeAt(s string) []int {
	out := make([]int, 0, len(s))
	for _, c := range s {
		out = append(out, int(c))
	}
	return out
}

func fromCharCode(codes ...int) string {
	b := make([]byte, 0, len(codes))
	for _, c := range codes {
		b = append(b, byte(c))
	}
	return string(b)
}

func endCheckNum(arr []int) int {
	r := 0
	for _, i := range arr {
		r ^= i
	}
	return r
}

func rc4EncryptGo(plain, key string) string {
	c, err := rc4.NewCipher([]byte(key))
	if err != nil {
		return plain
	}
	src := []byte(plain)
	dst := make([]byte, len(src))
	c.XORKeyStream(dst, src)
	return string(dst)
}

// 对应 Python _random_list
func randomList(a *float64, b, c, d, e, f, g int) []int {
	var r float64
	if a != nil {
		r = *a
	} else {
		r = rand.Float64() * 10000
	}
	v1 := int(r) & 255
	v2 := int(r) >> 8
	return []int{
		v1 & b | d,
		v1 & c | e,
		v2 & b | f,
		v2 & c | g,
	}
}

func (a *ABogus) list1(r *float64) []int { return randomList(r, 170, 85, 1, 2, 5, 45&170) }
func (a *ABogus) list2(r *float64) []int { return randomList(r, 170, 85, 1, 0, 0, 0) }
func (a *ABogus) list3(r *float64) []int { return randomList(r, 170, 85, 1, 0, 5, 0) }

func (a *ABogus) generateString1(r1, r2, r3 *float64) string {
	l1 := a.list1(r1)
	l2 := a.list2(r2)
	l3 := a.list3(r3)
	return fromCharCode(l1...) + fromCharCode(l2...) + fromCharCode(l3...)
}

// 对应 Python _sm3_to_array
func sm3ToInts(h string) []int {
	out := make([]int, 0, len(h)/2)
	for i := 0; i+1 < len(h); i += 2 {
		v, _ := hex.DecodeString(h[i : i+2])
		out = append(out, int(v[0]))
	}
	return out
}

// 对应 Python _generate_params_code / _generate_method_code 的二次 SM3
func (a *ABogus) sm3ToArray(data string) []int {
	h1 := sm3Hex(append([]byte(data), []byte(aBogusEndStr)...))
	arr1 := sm3ToInts(h1)
	h2 := sm3Hex(intsToBytes(arr1))
	return sm3ToInts(h2)
}

func intsToBytes(arr []int) []byte {
	b := make([]byte, len(arr))
	for i, v := range arr {
		b[i] = byte(v)
	}
	return b
}

// 对应 Python _list_4
func list4(a, b, c, d, e, f, g, h, i, j, k, m, n, o, p, q, r int) []int {
	return []int{
		44, a, 0, 0, 0, 0, 24, b, n, 0, c, d, 0, 0, 0, 1, 0, 239,
		e, o, f, g, 0, 0, 0, 0, h, 0, 0, 14, i, j, 0, k, m, 3, p, 1,
		q, 1, r, 0, 0, 0,
	}
}

func (a *ABogus) list4List(urlParams, method string, startTime, endTime int64) []int {
	if startTime == 0 {
		startTime = time.Now().UnixNano() / int64(time.Millisecond)
	}
	if endTime == 0 {
		endTime = startTime + int64(rand.Intn(5)+4)
	}
	paramsArr := a.sm3ToArray(urlParams)
	methodArr := a.sm3ToArray(method + aBogusEndStr)
	return list4(
		int((endTime>>24)&255), paramsArr[21], a.uaCode[23],
		int((endTime>>16)&255), paramsArr[22], a.uaCode[24],
		int((endTime>>8)&255), int(endTime&255),
		int((startTime>>24)&255), int((startTime>>16)&255),
		int((startTime>>8)&255), int(startTime&255),
		methodArr[21], methodArr[22],
		int((endTime/256/256/256/256)&0xFF),
		int((startTime/256/256/256/256)&0xFF),
		a.browserLen,
	)
}

func (a *ABogus) generateString2(urlParams, method string, startTime, endTime int64) string {
	arr := a.list4List(urlParams, method, startTime, endTime)
	e := endCheckNum(arr)
	arr = append(arr, a.browserCode...)
	arr = append(arr, e)
	return rc4EncryptGo(fromCharCode(arr...), "y")
}

// 对应 Python _generate_result (charset s4)
func generateResult(s string) string {
	cs := aBogusS4
	var result []byte
	for i := 0; i < len(s); i += 3 {
		remaining := len(s) - i
		if remaining >= 3 {
			n := (int(s[i]) << 16) | (int(s[i+1]) << 8) | int(s[i+2])
			result = append(result, cs[(n>>18)&63], cs[(n>>12)&63], cs[(n>>6)&63], cs[n&63])
		} else if remaining == 2 {
			n := (int(s[i]) << 16) | (int(s[i+1]) << 8)
			result = append(result, cs[(n>>18)&63], cs[(n>>12)&63], cs[(n>>6)&63])
		} else {
			n := int(s[i]) << 16
			result = append(result, cs[(n>>18)&63], cs[(n>>12)&63])
		}
	}
	padding := (4 - len(result)%4) % 4
	for i := 0; i < padding; i++ {
		result = append(result, '=')
	}
	return string(result)
}

// GetValue 生成 A-Bogus 签名（urlParams 为已 urlencode 的字符串）。
func (a *ABogus) GetValue(urlParams, method string, startTime, endTime int64) string {
	if method == "" {
		method = "GET"
	}
	string1 := a.generateString1(nil, nil, nil)
	string2 := a.generateString2(urlParams, method, startTime, endTime)
	return generateResult(string1 + string2)
}

// abogusSign 供插件调用：对查询字符串生成 A-Bogus 签名值（未做 URL 编码）。
func abogusSign(query string) string {
	return NewABogus().GetValue(query, "GET", 0, 0)
}
