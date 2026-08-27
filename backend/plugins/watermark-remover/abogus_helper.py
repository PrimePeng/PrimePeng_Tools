# abogus_helper.py — 自包含抖音 A-Bogus 签名（纯 Python SM3，零外部依赖）
# 供 verify_local.py 在本机验证插件签名逻辑使用，无需 pip install gmssl。

import re
from random import randint, random
from time import time
from urllib.parse import urlencode


def _sm3(msg: bytes) -> str:
    IV = [0x7380166F, 0x4914B2B9, 0x172442D7, 0xDA8A0600,
          0xA96F30BC, 0x163138AA, 0xE38DEE4D, 0xB0FB0E4E]

    def rotl(x, n):
        n &= 31
        return ((x << n) | (x >> (32 - n))) & 0xFFFFFFFF

    def t(j):
        return 0x79CC4519 if j < 16 else 0x7A879D8A

    def ff(j, x, y, z):
        return x ^ y ^ z if j < 16 else (x & y) | (x & z) | (y & z)

    def gg(j, x, y, z):
        return x ^ y ^ z if j < 16 else (x & y) | (~x & z)

    def p0(x):
        return x ^ rotl(x, 9) ^ rotl(x, 17)

    def p1(x):
        return x ^ rotl(x, 15) ^ rotl(x, 23)

    m = bytearray(msg)
    length = (len(m) * 8) & 0xFFFFFFFFFFFFFFFF
    m.append(0x80)
    while (len(m) * 8) % 512 != 448:
        m.append(0)
    m += length.to_bytes(8, "big")
    V = IV[:]
    for i in range(0, len(m), 64):
        block = m[i:i + 64]
        W = [int.from_bytes(block[j:j + 4], "big") for j in range(0, 64, 4)]
        for j in range(16, 68):
            W.append(p1(W[j - 16] ^ W[j - 9] ^ rotl(W[j - 3], 15)) ^ rotl(W[j - 13], 7) ^ W[j - 6])
        W1 = [W[j] ^ W[j + 4] for j in range(64)]
        A, B, C, D, E, F, G, H = V
        for j in range(64):
            SS1 = rotl((rotl(A, 12) + E + rotl(t(j), j)) & 0xFFFFFFFF, 7)
            SS2 = SS1 ^ rotl(A, 12)
            TT1 = (ff(j, A, B, C) + D + SS2 + W1[j]) & 0xFFFFFFFF
            TT2 = (gg(j, E, F, G) + H + SS1 + W[j]) & 0xFFFFFFFF
            D, C, B, A = C, rotl(B, 9), A, TT1
            H, G, F, E = G, rotl(F, 19), E, p0(TT2)
        V = [(x ^ y) & 0xFFFFFFFF for x, y in zip(V, [A, B, C, D, E, F, G, H])]
    return "".join(f"{x:08x}" for x in V)


class _SM3:
    @staticmethod
    def sm3_hash(data_list):
        return _sm3(bytes(data_list))


sm3 = _SM3()


class func:
    @staticmethod
    def bytes_to_list(b):
        return list(b)


class ABogus:
    _charsets = {
        "s4": "Dkdpgh2ZmsQB80/MfvV36XI1R45-WUAlEixNLwoqYTOPuzKFjJnry79HbGcaStCe",
    }
    _end_string = "cus"
    _browser = "1536|742|1536|864|0|0|0|0|1536|864|1536|864|1536|742|24|24|MacIntel"
    _reg_init = [1937774191, 1226093241, 388252375, 3666478592, 2842636476, 372324522, 3817729613, 2969243214]

    def __init__(self, platform=None):
        self.ua_code = [76, 98, 15, 131, 97, 245, 224, 133, 122, 199, 241, 166, 79, 34, 90, 191,
                        128, 126, 122, 98, 66, 11, 14, 40, 49, 110, 110, 173, 67, 96, 138, 252]
        self.browser = self._generate_browser_info(platform) if platform else self._browser
        self.browser_len = len(self.browser)
        self.browser_code = [ord(c) for c in self.browser]

    @classmethod
    def _list_1(cls, r=None, a=170, b=85, c=45):
        return cls._random_list(r, a, b, 1, 2, 5, c & a)

    @classmethod
    def _list_2(cls, r=None, a=170, b=85):
        return cls._random_list(r, a, b, 1, 0, 0, 0)

    @classmethod
    def _list_3(cls, r=None, a=170, b=85):
        return cls._random_list(r, a, b, 1, 0, 5, 0)

    @staticmethod
    def _random_list(a=None, b=170, c=85, d=0, e=0, f=0, g=0):
        r = a if a is not None else (random() * 10000)
        v = [r, int(r) & 255, int(r) >> 8]
        return [v[1] & b | d, v[1] & c | e, v[2] & b | f, v[2] & c | g]

    @staticmethod
    def _from_char_code(*args):
        return "".join(chr(c) for c in args)

    def _generate_string_1(self, r1=None, r2=None, r3=None):
        return (self._from_char_code(*self._list_1(r1)) +
                self._from_char_code(*self._list_2(r2)) +
                self._from_char_code(*self._list_3(r3)))

    def _generate_string_2(self, url_params, method="GET", start_time=0, end_time=0):
        a = self._list_4_list(url_params, method, start_time, end_time)
        e = 0
        for i in a:
            e ^= i
        a.extend(self.browser_code)
        a.append(e)
        return self._rc4_encrypt(self._from_char_code(*a), "y")

    def _list_4_list(self, url_params, method="GET", start_time=0, end_time=0):
        start_time = start_time or int(time() * 1000)
        end_time = end_time or (start_time + randint(4, 8))
        params_arr = self._sm3_to_array(self._sm3_to_array(url_params + self._end_string))
        method_arr = self._sm3_to_array(self._sm3_to_array(method + self._end_string))
        return self._list_4(
            (end_time >> 24) & 255, params_arr[21], self.ua_code[23],
            (end_time >> 16) & 255, params_arr[22], self.ua_code[24],
            (end_time >> 8) & 255, (end_time >> 0) & 255,
            (start_time >> 24) & 255, (start_time >> 16) & 255,
            (start_time >> 8) & 255, (start_time >> 0) & 255,
            method_arr[21], method_arr[22],
            (end_time // 256 // 256 // 256 // 256) & 0xFF,
            (start_time // 256 // 256 // 256 // 256) & 0xFF,
            self.browser_len)

    @staticmethod
    def _list_4(a, b, c, d, e, f, g, h, i, j, k, m, n, o, p, q, r):
        return [44, a, 0, 0, 0, 0, 24, b, n, 0, c, d, 0, 0, 0, 1, 0, 239,
                e, o, f, g, 0, 0, 0, 0, h, 0, 0, 14, i, j, 0, k, m, 3, p, 1,
                q, 1, r, 0, 0, 0]

    def _sm3_to_array(self, data):
        if isinstance(data, str):
            b = data.encode("utf-8")
        else:
            b = bytes(data)
        h = sm3.sm3_hash(func.bytes_to_list(b))
        return [int(h[i:i + 2], 16) for i in range(0, len(h), 2)]

    @staticmethod
    def _rc4_encrypt(plaintext, key):
        s = list(range(256))
        j = 0
        for i in range(256):
            j = (j + s[i] + ord(key[i % len(key)])) % 256
            s[i], s[j] = s[j], s[i]
        i = j = 0
        result = []
        for ch in plaintext:
            i = (i + 1) % 256
            j = (j + s[i]) % 256
            s[i], s[j] = s[j], s[i]
            t = (s[i] + s[j]) % 256
            result.append(chr(s[t] ^ ord(ch)))
        return "".join(result)

    @staticmethod
    def _generate_browser_info(platform):
        inner_w = randint(1280, 1920)
        inner_h = randint(720, 1080)
        outer_w = randint(inner_w, 1920)
        outer_h = randint(inner_h, 1080)
        values = [inner_w, inner_h, outer_w, outer_h, 0, 0, 0, 0,
                  outer_w, outer_h, outer_w, outer_h, inner_w, inner_h, 24, 24, platform]
        return "|".join(str(v) for v in values)

    @classmethod
    def _generate_result(cls, s, charset="s4"):
        cs = cls._charsets[charset]
        result = []
        for i in range(0, len(s), 3):
            remaining = len(s) - i
            if remaining >= 3:
                n = (ord(s[i]) << 16) | (ord(s[i + 1]) << 8) | ord(s[i + 2])
                result += [cs[(n >> 18) & 63], cs[(n >> 12) & 63], cs[(n >> 6) & 63], cs[n & 63]]
            elif remaining == 2:
                n = (ord(s[i]) << 16) | (ord(s[i + 1]) << 8)
                result += [cs[(n >> 18) & 63], cs[(n >> 12) & 63], cs[(n >> 6) & 63]]
            else:
                n = ord(s[i]) << 16
                result += [cs[(n >> 18) & 63], cs[(n >> 12) & 63]]
        result.append("=" * ((4 - len(result) % 4) % 4))
        return "".join(result)

    def get_value(self, url_params, method="GET", start_time=0, end_time=0):
        if isinstance(url_params, dict):
            url_params = urlencode(url_params)
        string_1 = self._generate_string_1()
        string_2 = self._generate_string_2(url_params, method, start_time, end_time)
        return self._generate_result(string_1 + string_2, "s4")
