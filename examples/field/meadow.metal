// Terrain adapted from Susuki (see LICENSE). See meadow.go for the CPU path.
inline float3 terrain(float2 w, float2 size, float time, constant float4 *params) {
    auto path = params[0], clearing = params[1], water = params[2];
    // The edge noise reaches 12 pixels. Skip the lookup inside the map.
    auto past = max(max(-w.x, w.x - size.x), max(-w.y, w.y - size.y));
    if (past > -12 && past > (vnoise(w, 23.0) - 0.5) * 24.0) { return select(float3(24.0, 30.0, 22.0), float3(30.0, 36.0, 25.0), hash2(int2(w)) > 0.6); }
    auto speck = hash2(int2(w));
    auto yard = clearing.xy;
    auto south = w.y - yard.y;
    auto d = length(w - yard) - clearing.z;
    if (south > 0.0) {
        auto mid = yard.x + path.x * sin(south * 6.2832 / path.y) * clamp((south - 340.0) / 300.0, 0.0, 1.0);
        d = min(d, abs(w.x - mid) - path.z);
    }
    // Restrict edge noise to the same strips as meadowPixel.
    if (abs(d) < 7.0) d += (vnoise(w, 11.0) - 0.5) * 7.0;
    if (water.w > 0.0 && abs(w.y - water.x) < abs(water.y) + water.w + 5.0) {
        // The stream runs east. Two noises drive the ripples and foam.
        auto dw = abs(w.y - (water.x + water.y * sin(w.x * 6.2832 / water.z))) - water.w + (vnoise(w, 9.0) - 0.5) * 5.0;
        if (dw < 0.0) {
            auto t = time;
            auto q = float2(w.x - floor(t * 24.0), w.y);
            auto q2 = float2(w.x - floor(t * 41.0), w.y);
            auto n = vnoise(float2(q.x, q.y * 2.6), 13.0);
            auto n2 = vnoise(float2(q2.x, q2.y * 3.4), 6.0);
            auto glint = hash2(int2(int(q2.x) / 3, int(w.y))) > 0.93 && n2 > 0.55;
            if (dw > -2.0 && n2 > 0.42) { return float3(150.0, 184.0, 182.0); }
            if (d < 0.0) {
                if (speck > 0.9) { return float3(150.0, 140.0, 112.0); }
                if (glint) { return float3(196.0, 222.0, 214.0); }
                return select(float3(96.0, 132.0, 128.0), float3(112.0, 148.0, 140.0), n > 0.5);
            }
            if (glint) { return float3(186.0, 220.0, 218.0); }
            if (n > 0.62) { return float3(78.0, 128.0, 140.0); }
            if (n > 0.40) { return float3(54.0, 98.0, 116.0); }
            return float3(40.0, 76.0, 96.0);
        }
        if (dw < 2.5 && d >= 0.0) { return float3(60.0, 58.0, 40.0); }  // a wet bank
    }
    if (d < 0.0) {
        if (speck > 0.95) { return float3(178.0, 150.0, 110.0); }  // pebbles
        if (speck < 0.08) { return float3(126.0, 98.0, 68.0); }
        if (d > -2.5) { return float3(128.0, 100.0, 68.0); }  // darker toward the grass
        return float3(152.0, 122.0, 84.0);
    }
    if (d < 2.0) { return float3(66.0, 66.0, 36.0); }
    auto n2 = vnoise(w + float2(311.0, 97.0), 53.0);
    auto bare = vnoise(w, 190.0) * 0.65 + n2 * 0.35;
    auto dither = (speck - 0.5) * 0.09;
    if (bare + dither > 0.63) {
        if (speck > 0.93) { return float3(132.0, 106.0, 72.0); }
        if (speck < 0.05) { return float3(96.0, 78.0, 54.0); }
        auto blotch = vnoise(w + float2(57.0, 911.0), 19.0) + dither * 3.0;
        if (blotch > 0.66) { return float3(102.0, 90.0, 56.0); }  // a little moss
        return select(float3(110.0, 88.0, 60.0), float3(120.0, 96.0, 64.0), bare + dither > 0.69);
    }
    if (bare + dither > 0.60) { return float3(88.0, 82.0, 46.0); }  // thin grass round the bare patches
    auto tone = n2 + (speck - 0.5) * 0.25;
    if (tone > 0.62) { return float3(96.0, 100.0, 48.0); }
    if (tone > 0.38) { return float3(82.0, 90.0, 44.0); }
    return float3(70.0, 80.0, 42.0);
}
