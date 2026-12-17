// Adapted from Susuki's slice, sprite and UI shaders (see LICENSE).
#include <metal_stdlib>
using namespace metal;

struct Globals {
    float4 view, cam, shake, light, bg, size, wind, wind2;
    float4 pushers[16], blink[128];
    float4 gradeMul, gradeAdd, lights[16], lightColor[16], params[3], weather;
};

constant uint Lamp = 4, Shadow = 8, Object = 16;

inline float2 rotate2(float2 p, float2 cs) {
    return float2(p.x * cs.x - p.y * cs.y, p.x * cs.y + p.y * cs.x);
}
inline float2 project(float2 p, constant Globals &g) {
    return rotate2(p, g.cam.zw) * float2(1, g.view.z);
}
inline float2 screen(float2 p, constant Globals &g) {
    return floor(project(p - g.cam.xy, g) + g.view.xy * .5 + .5) + g.shake.xy;
}
inline float4 clipPoint(float2 p, float z, constant Globals &g) {
    return float4(p / g.view.xy * float2(2, -2) + float2(-1, 1), z, 1);
}
inline float2 corner(uint i) { return float2(i & 1u, i >> 1u); }

struct Pose {
    float2 pos, rot, offset;
    float time;
    uint flags;
};
struct Plane {
    ushort4 rect;
    short2 origin;
    short height, shadow;
    float lift, depth, bend;
    short2 shift;
};
struct StackOut {
    float4 pos [[position]];
    float4 center [[flat]];
    ushort4 rect [[flat]];
    short2 origin [[flat]];
    uint flags [[flat]], height [[flat]], hides [[flat]];
    float time [[flat]], trodden [[flat]], lift [[flat]];
};

// xy is wind and deflection, z the pressure, w how deep a path a
// character treads through soft growth.
inline float4 lean(float2 p, constant Globals &g) {
    float2 dir = g.wind.xy;
    float t = g.wind.w;
    float u = (dot(p, dir) - t * g.wind2.y) / max(g.wind2.x, 1.f);
    float v = dot(p, float2(-dir.y, dir.x)) / max(g.wind2.x, 1.f);
    float gust = .5 + .3 * sin(6.2832 * (u + .12 * sin(3.7 * v))) + .2 * sin(6.2832 * (2.3 * u + .6 * v) + 1.7);
    float flutter = .1 * sin(t * 5.3 + dot(p, float2(.37, .61)));
    float2 l = dir * g.wind.z * (gust + flutter);
    float press = 0, tread = 0;
    for (uint i = 0; i < uint(g.wind2.z); ++i) {
        float4 a = g.pushers[i];
        float2 d = p - a.xy;
        float r = length(d);
        if (r < a.z) {
            float near = 1 - r / a.z;
            l += d / max(r, .001f) * (near * near * a.w);
            press += near * near * a.w;
            tread = max(tread, min(near * 2, 1.f) * min(a.w, 1.f));
        }
    }
    return float4(l / max(length(l), 1.f), min(press, 1.f), tread);
}

vertex StackOut stackVS(uint vi [[vertex_id]], uint ii [[instance_id]],
                         constant Globals &g [[buffer(0)]],
                         device const uint2 *refs [[buffer(1)]],
                         device const Pose *poses [[buffer(2)]],
                         device const Plane *planes [[buffer(3)]]) {
    uint2 ref = refs[ii];
    Pose obj = poses[ref.x];
    uint index = (ref.y & 0x7fffffffu) + ((ref.y >> 31) * uint(g.view.w));
    Plane layer = planes[index];
    float2 c = screen(obj.pos, g) + obj.offset + float2(layer.shift);
    if (layer.shadow) c += layer.lift;
    else c.y -= layer.lift;
    float2 quad = obj.rot;
    if (obj.flags & 32768u) quad /= dot(quad, quad);

    float trodden = 0;
    bool gone = false;
    if (layer.bend != 0) {
        float bend = abs(layer.bend);
        float4 l = lean(obj.pos, g);
        c += floor(project(l.xy, g) * bend + .5);
        if (layer.bend < 0) {
            trodden = l.w;
            gone = layer.lift * l.w > 3;
        } else if (!layer.shadow) {
            c.y += floor(l.z * bend * .5 + .5);
        }
    }
    // The inverse lookup rejects samples outside the cell. Pad only for
    // raster edge rounding, especially on narrow blades of grass.
    constexpr float guard = .0625;
    float2 lo = float2(layer.origin) - guard;
    float2 hi = float2(layer.origin) + float2(layer.rect.zw) + guard;
    uint hides = 0;
    if (layer.lift > 3 && !layer.shadow && layer.bend >= 0) {
        float reach = length(max(abs(lo), abs(hi))) * length(quad) + 20;
        for (uint i = 0; i < uint(g.wind2.z); ++i) {
            float2 off = g.pushers[i].xy - obj.pos;
            if (dot(off, off) < 4) { hides = 0; break; }
            float2 d = c - (screen(g.pushers[i].xy, g) - float2(0, 15));
            if (dot(d, d) < reach * reach) hides |= 1u << i;
        }
    }
    float2 s = c + rotate2(mix(lo, hi, corner(vi)), quad) * float2(1, g.view.z);
    StackOut out;
    out.pos = gone ? float4(0, 0, 2, 1) : clipPoint(s, layer.depth, g);
    out.center = float4(c, obj.rot);
    out.rect = layer.rect;
    out.origin = layer.origin;
    out.flags = obj.flags | uint(layer.shadow);
    out.height = uint(layer.height);
    out.hides = hides;
    out.time = obj.time;
    out.trodden = trodden;
    out.lift = layer.lift;
    return out;
}

struct Surface {
    float4 color [[color(0)]];
    uint2 info [[color(1)]];
};
// A camera may move between two simulation updates. Restore the
// stationary objects at the new pixel offset, including the depth that
// occludes moving stacks, upright sprites and effects.
struct Backdrop {
    float4 color [[color(0)]];
    uint2 info [[color(1)]];
    float depth [[depth(any)]];
};
fragment Backdrop backdropFS(float4 pos [[position]], constant Globals &g [[buffer(0)]],
                             texture2d<float> color [[texture(0)]], texture2d<uint> info [[texture(1)]],
                             depth2d<float, access::read> depth [[texture(2)]]) {
    uint2 p = uint2(pos.xy + g.size.zw);
    return {color.read(p), info.read(p).rg, depth.read(p)};
}

fragment Surface stackFS(StackOut f [[stage_in]], constant Globals &g [[buffer(0)]],
                         texture2d<float> atlas [[texture(0)]]) {
    float2 e = f.pos.xy - f.center.xy;
    e.y /= g.view.z;
    float2 s = rotate2(e, float2(f.center.z, -f.center.w));
    int2 p = int2(floor(s)) - int2(f.origin);
    if (any(uint2(p) >= uint2(f.rect.zw))) discard_fragment();
    float4 texel = atlas.read(uint2(f.rect.xy) + uint2(p));
    uint code = uint(texel.a * 255 + .5);
    if (!code) discard_fragment();
    uint mask = f.hides;
    while (mask) {
        uint i = ctz(mask);
        mask &= mask - 1;
        float2 feet = screen(g.pushers[i].xy, g);
        if (f.lift <= feet.y - f.pos.y + 3) continue;
        float2 d = (f.pos.xy - (feet - float2(0, 15))) / float2(11, 20);
        float far = dot(d, d);
        if (far >= 1) continue;
        int2 xy = int2(f.pos.xy);
        if (((xy.x + xy.y) & 1) || (far <= .55 && (xy.y & 1))) discard_fragment();
    }
    if (f.flags & 256u) return {float4(0, 0, 0, 1), uint2(0, Shadow)};
    float3 rgb = texel.rgb;
    uint lamp = 0;
    if (code != 255) {
        lamp = (code - 2) & 1;
        uint n = (code - 2) >> 1;
        if (n > 0) {
            uint i = ((f.flags & 63) + n - 1) * 2;
            float phase = fract(f.time / g.blink[i+1].x + g.blink[i+1].y);
            if (phase >= g.blink[i].w) { rgb = g.blink[i].rgb / 255; lamp = 0; }
        }
    }
    uint flash = ((f.flags >> 9) & 63) * 255 / 63;
    return {float4(rgb * (1 - .55 * f.trodden), 1),
            uint2(f.height, Object | (lamp * Lamp) | ((f.flags >> 6) & 3) | (flash << 8))};
}

struct Sprite {
    float2 pos;
    float lift, scale, spin, bias;
    ushort4 rect, cell;
    short4 misc;
    uchar4 tint, extra;
};
struct Billboard {
    float4 pos [[position]];
    float2 local;
    float rise;
    ushort4 rect [[flat]];
    short4 misc [[flat]];
    float4 tint [[flat]], more [[flat]];
};
vertex Billboard spriteVS(uint vi [[vertex_id]], uint ii [[instance_id]],
                          constant Globals &g [[buffer(0)]], device const Sprite *cells [[buffer(1)]]) {
    Sprite a = cells[ii];
    float2 c = screen(a.pos, g);
    Billboard out;
    out.rect = a.rect;
    out.misc = a.misc;
    out.tint = float4(a.tint) / 255;
    out.more = float4(float(a.extra.x) / 255, a.lift, a.bias, 0);
    float2 s;
    if (a.misc.w & 4) {
        float2 r = float2(a.misc.xy);
        out.local = mix(-r, r, corner(vi));
        s = c + float2(a.lift, a.lift * .5) + out.local;
        out.rise = 0;
    } else {
        c.y -= floor(a.lift + .5);
        // Keep the original quad and pivot through rotation. A smaller
        // quad rounds interpolated coordinates differently at texel edges.
        out.local = float2(a.cell.zw) * corner(vi);
        out.misc.xy = short2(a.cell.xy);
        float2 q = rotate2(out.local - float2(a.misc.xy), float2(cos(a.spin), sin(a.spin))) * a.scale;
        s = c + q;
        out.rise = -q.y;
    }
    out.pos = clipPoint(s, 0, g);
    return out;
}
inline float depthOf(Billboard f) { return (max(f.more.y + f.rise, 0.f) + 1 + f.more.z) / 1024; }
inline float4 cellAt(Billboard f, texture2d<float> atlas) {
    uint2 p = uint2(floor(f.local)) - uint2(f.misc.xy);
    if (any(p >= uint2(f.rect.zw))) return 0;
    return atlas.read(uint2(f.rect.xy) + p);
}
struct Solid {
    float4 color [[color(0)]];
    uint2 info [[color(1)]];
    float depth [[depth(any)]];
};
fragment Solid spriteFS(Billboard f [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
    if (f.misc.w & 4) {
        float2 e = f.local / float2(f.misc.xy);
        if (dot(e, e) > 1) discard_fragment();
        return {float4(0, 0, 0, 1), uint2(0, Shadow), .5 / 1024};
    }
    float4 t = cellAt(f, atlas);
    if (t.a < .5) discard_fragment();
    uint flags = Object | 1u | (uint(f.more.x * 255 + .5) << 8);
    return {float4(t.rgb * f.tint.rgb, 1), uint2(f.misc.z, flags), depthOf(f)};
}
struct Effect {
    float4 fx [[color(0)]], glow [[color(1)]];
    float depth [[depth(any)]];
};
fragment Effect effectFS(Billboard f [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
    float4 t = cellAt(f, atlas);
    float a = t.a * f.tint.a;
    if (a <= 0) discard_fragment();
    float3 rgb = mix(t.rgb * f.tint.rgb, float3(1), f.more.x) * a;
    return {float4(rgb, (f.misc.w & 1) ? 0.f : a), (f.misc.w & 2) ? float4(rgb, a) : float4(0), depthOf(f)};
}

struct Quad { packed_float4 rect; uint glyph; uchar4 tint; };
struct Text {
    float4 pos [[position]];
    float2 uv;
    uint glyph [[flat]];
    float4 tint [[flat]];
};
vertex Text overlayVS(uint vi [[vertex_id]], uint ii [[instance_id]], constant Globals &g [[buffer(0)]],
                      device const Quad *quads [[buffer(1)]]) {
    Quad q = quads[ii];
    float4 box = float4(q.rect);
    return {clipPoint(box.xy + corner(vi) * box.zw, 0, g), corner(vi) * float2(5, 7), q.glyph, float4(q.tint) / 255};
}
fragment float4 overlayFS(Text f [[stage_in]], texture2d<float> font [[texture(0)]]) {
    if (f.glyph && font.read(uint2(f.uv) + uint2((f.glyph - 32) * 6, 0)).r < .5) discard_fragment();
    return f.tint;
}
