// Lighting and terrain, adapted from Susuki (see LICENSE).
// Each 8x8 tile records the largest lamp and whether an effect glows.
// Spreading this mask bounds the expensive halo lookup to nearby tiles.

vertex float4 screenVS(uint vi [[vertex_id]]) {
    return float4(corner(vi) * 4 - 1, 0, 1);
}

fragment uint lampFS(float4 pos [[position]], texture2d<uint> info [[texture(0)]],
                     texture2d<float> glow [[texture(1)]]) {
    uint2 p = uint2(pos.xy) * 8;
    uint k = 0, shining = 0;
    for (uint y = 0; y < 8; y++) {
        for (uint x = 0; x < 8; x++) {
            uint2 q = p + uint2(x, y);
            uint flags = info.read(q).g;
            if (flags & Lamp) k = max(k, flags & 3u);
            if (any(glow.read(q).rgb > 0)) shining = 4;
        }
    }
    return k | shining;
}

fragment uint spreadFS(float4 pos [[position]], texture2d<uint> mask [[texture(0)]]) {
    uint k = 0, shining = 0;
    for (int y = -2; y <= 2; y++) {
        for (int x = -2; x <= 2; x++) {
            uint val = mask.read(uint2(int2(pos.xy) + int2(x,y))).r;
            // A tile two steps away starts at least nine pixels from
            // this tile. Only a size-three lamp reaches that far.
            if (abs(x) == 2 || abs(y) == 2) val = (val & 3u) == 3u ? 3u : 0u;
            k = max(k, val & 3u);
            shining |= val & 4u;
        }
    }
    return k | shining;
}

inline float3 halo(int2 p, uint mask, texture2d<uint> info, texture2d<float> color, texture2d<float> glow) {
    float3 sum = 0;
    bool shining = (mask & 4) != 0;
    int reach = 4 * int(max(mask & 3u, shining ? 2u : 0u));
    for (int y = -reach; y <= reach; y++) {
        for (int x = -reach; x <= reach; x++) {
            uint2 q = uint2(p + int2(x,y));
            uint flags = info.read(q).g;
            float k = float(flags & 3);
            float3 shine;
            if (flags & Lamp) {
                shine = color.read(q).rgb;
            } else {
                if (!shining) continue;
                shine = glow.read(q).rgb * .4;
                if (all(shine <= 0)) continue;
                k = 2;
            }
            float r = 4 * k + .3, d = length(float2(x, y));
            if (d > r || d == 0) continue;
            float w = 1 - d / r;
            sum += shine * 255 * (w * w * .085 / (k * k));
        }
    }
    return sum;
}

// The floor and noise functions also drive placement on the CPU.
inline float3 px(float3 v) { return floor(clamp(v, float3(0.0), float3(255.0)) + 0.5); }

// A number 0..1 for a whole-number place. Integer arithmetic only, so Go computes the very same numbers and
// can plant grass where this file paints grass.
inline float hash2(int2 p) {
    auto h = (uint(p.x) * 0x9E3779B1u) ^ (uint(p.y) * 0x85EBCA77u);
    h ^= h >> 15u; h *= 0x2C1B3C6Du; h ^= h >> 12u; h *= 0x297A2D39u; h ^= h >> 15u;
    return float(h & 0xFFFFu) / 65535.0;
}
// What breaks up the edge between two steps of light, glow or fog at a screen pixel: 0..1. Either random specks, or
// Bayer's ordered pattern, which is fixed to the ground so that it does not slide over it when the camera moves.
// Objects keep the specks: over art as detailed as a tree the pattern looks like a net.
inline float grain(constant Globals &g, float2 p, bool ordered) {
    if (!ordered) { return hash2(int2(p)); }
    auto q = uint2(int2(p - g.shake.xy + floor(g.shake.zw + 0.5)) + 4096);
    auto one = ((q.x ^ q.y) & 1u) * 2u + (q.y & 1u);  // 2 x 2: 0 2 / 3 1, so half of it is a checkerboard
    auto two = (((q.x ^ q.y) >> 1u) & 1u) * 2u + ((q.y >> 1u) & 1u);
    if (g.weather.z < 3.0) { return (float(one) + 0.5) / 4.0; }
    return (float(one * 4u + two) + 0.5) / 16.0;
}
// Smooth noise 0..1 that changes over about `cell` px.
inline float vnoise(float2 p, float cell) {
    auto q = p / cell;
    auto i = floor(q);
    auto f = q - i;
    auto u = f * f * (3.0 - 2.0 * f);
    auto n = int2(i);
    return mix(mix(hash2(n), hash2(n + int2(1, 0)), u.x), mix(hash2(n + int2(0, 1)), hash2(n + int2(1, 1)), u.x), u.y);
}

inline float3 terrain(float2 w, float2 size, float time, constant float4 *params);
inline float2 world_at(constant Globals &g, float2 p) {
    auto r = float2(p.x - g.view.x * 0.5 - g.shake.x, (p.y - g.view.y * 0.5 - g.shake.y) / g.view.z);
    return floor(g.cam.xy + float2(r.x * g.cam.z + r.y * g.cam.w, -r.x * g.cam.w + r.y * g.cam.z));
}

inline int heightAt(texture2d<uint> info, int2 p) { return int(info.read(uint2(p)).r); }

fragment float4 lightFS(float4 pos [[position]], constant Globals &g [[buffer(0)]],
                        texture2d<float> color [[texture(0)]], texture2d<uint> info [[texture(1)]],
                        texture2d<uint> spread [[texture(2)]], texture2d<float> fx [[texture(3)]],
                        texture2d<float> glow [[texture(4)]]) {
    int2 p = int2(pos.xy);
    uint2 me = info.read(uint2(p)).rg;
    bool object = (me.g & Object) != 0, lamp = (me.g & Lamp) != 0;
    bool lit = g.light.w > .5;
    float3 rgb = color.read(uint2(p)).rgb * 255;
    bool outline = false;
    if (object && lit && !lamp) {
        int k = int(me.g & 3), h = int(me.r);
        float lx = g.light.x, ly = g.light.y, wx = abs(lx);
        int sx = lx > .2 ? 1 : (lx < -.2 ? -1 : 0);
        float f = 1;
        if (heightAt(info, p + int2(0,-1)) > h) f = .82 + .3 * ly;
        if (sx) {
            int toward = heightAt(info, p + int2(sx * 2*k, 0));
            int away = heightAt(info, p - int2(sx * 2*k, 0));
            if (toward >= h + 2*k) f *= 1 - .38 * wx;
            else if (toward < h - k) f *= 1 + .28 * wx;
            if (away < h - k && toward >= h - k) f *= 1 - .16 * wx;
        }
        if (ly < -.2 && heightAt(info, p + int2(0, -3*k)) > h + 4*k) f *= 1 + .3 * ly;
        if (ly > .2 && heightAt(info, p + int2(0, 3*k)) > h + k) f *= 1 - .3 * ly;
        f *= .92;
        rgb = px(rgb * f * float3(.95, 1, 1.06));
    } else if (!object && g.light.z > .5) {
        uint sides = info.read(uint2(p + int2(-1,0))).g | info.read(uint2(p + int2(1,0))).g |
                     info.read(uint2(p + int2(0,-1))).g | info.read(uint2(p + int2(0,1))).g;
        outline = (sides & Object) != 0;
    }
    uint mask = spread.read(uint2(p) / 8).r;
    float3 acc = 0;
    if (mask && lit && !lamp) acc = halo(p, mask, info, color, glow);
    float m = max(acc.r, max(acc.g, acc.b));
    bool ordered = g.weather.z > .5 && !object;
    float speck = grain(g, pos.xy, ordered);
    float3 out;
    if (object || outline) {
        out = object ? rgb : float3(6, 8, 14);
        if (m >= 3 && !lamp) out = px(out + acc);
    } else {
        out = g.bg.w > .5 ? terrain(world_at(g, pos.xy), g.size.xy, g.wind.w, g.params) : g.bg.rgb;
        if (m >= 3) {
            float a = floor(min(170.f, m * 1.5f) + .5) / 255;
            if (ordered) a = floor(a * 8 + speck) / 8;
            out = px(acc / m * 255) * a + out * (1 - a);
        } else if (me.g & Shadow) {
            out *= 1 - 120.f / 255;
        }
    }
    if (g.gradeMul.w > .5 && !lamp) {
        float3 plain = out;
        out = out * g.gradeMul.rgb + g.gradeAdd.rgb;
        if (g.gradeAdd.w > 0) {
            float2 at = pos.xy;
            if (object) at.y += float(me.r);
            float2 w = world_at(g, at);
            float3 litBy = 0;
            float share = 0;
            for (int i = 0; i < int(g.gradeAdd.w); ++i) {
                float4 l = g.lights[i];
                float d = length(w - l.xy) / l.z;
                if (d >= 1) continue;
                float a = floor((1 - d) * (1 - d) * l.w * g.weather.w + .5 + (speck - .5) * (ordered ? .8 : .6)) / g.weather.w;
                litBy += g.lightColor[i].rgb * a;
                share += a;
            }
            if (share > 0) out = mix(out, plain * (litBy / share) * 1.12, min(share, 1.f));
        }
    }
    float t = g.wind.w;
    if (g.weather.y > 0) {
        float2 w = world_at(g, pos.xy) - g.wind.xy * (t * 16);
        float n = vnoise(w, 110) * .6 + vnoise(w + float2(t * 9, 0), 41) * .4;
        float a = floor(clamp(g.weather.y * (.2 + 1.1 * n), 0.f, .85f) * 7 + speck * .9) / 7;
        float3 veil = float3(172, 180, 188);
        if (g.gradeMul.w > .5) veil = veil * g.gradeMul.rgb + g.gradeAdd.rgb;
        out = mix(out, veil, lamp ? a * .45 : a);
    }
    if (g.weather.x > 0) {
        float rain = g.weather.x;
        out *= mix(float3(1), float3(.82, .87, .95), rain);
        float2 s = pos.xy + floor(project(g.cam.xy, g));
        int column = int(floor(s.x + s.y * .3));
        float h = hash2(int2(column, 11));
        float fall = (s.y - t * (250 + 150 * h)) / 96 + h * 7;
        if (fract(fall) < (6 + 6 * h) / 96 && hash2(int2(column, int(floor(fall)))) < .05 + .22 * rain) {
            out = mix(out, float3(196, 212, 232), .42f);
        } else if (!object) {
            int beat = int(floor(t * 9));
            int2 cell = int2(floor(world_at(g, pos.xy) / 3));
            if (hash2(cell + int2(beat * 131, beat * 57)) > 1 - .012 * rain) out = mix(out, float3(190, 206, 226), .5f);
        }
    }
    uint flash = me.g >> 8;
    if (object && flash) out = mix(out, float3(255), float(flash) / 255);
    float4 f = fx.read(uint2(p));
    out = out * (1 - f.a) + f.rgb * 255;
    return float4(out / 255, 1);
}
