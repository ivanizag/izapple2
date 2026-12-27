package main

import (
	"image"

	"fyne.io/fyne/v2/canvas"
)

/*
The CRT effect: the picture goes through a shader that curves it as the glass of
a tube, adds the glow of the phosphor and darkens the corners. The gaps between
the scan lines are already on the picture, with the screen modes that have them.
*/

const crtVersion = "#version 110\n"

const crtVersionES = `#version 100
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
`

const crtSource = `
uniform vec2 frame;
uniform vec4 bounds;
uniform sampler2D picture;

vec3 pick(vec2 at)
{
    return texture2D(picture, at).rgb;
}

void main()
{
    vec2 size = bounds.zw - bounds.xy;
    vec2 at = vec2(gl_FragCoord.x - bounds.x, frame.y - gl_FragCoord.y - bounds.y) / size;

    // Curved glass, with the picture a bit inside the frame of the monitor
    vec2 centered = at * 2.0 - 1.0;
    vec2 curved = centered * (1.0 + 0.045 * (centered.yx * centered.yx)) * 1.015;
    at = curved * 0.5 + 0.5;

    // Soft edge of the tube
    vec2 edge = smoothstep(vec2(0.0), vec2(0.006), at) * smoothstep(vec2(0.0), vec2(0.006), 1.0 - at);
    float inside = edge.x * edge.y;

    // Three samples on the height of a point, to not have bands when the window
    // has less lines than the picture
    vec2 third = vec2(0.0, 1.0 / (3.0 * size.y));
    vec3 color = (pick(at - third) + pick(at) + pick(at + third)) / 3.0;

    // Glow around the lit points
    vec3 glow = vec3(0.0);
    vec2 blur = vec2(1.0 / 280.0, 1.0 / 192.0);
    glow += pick(at + blur * vec2( 1.0,  0.0));
    glow += pick(at + blur * vec2(-1.0,  0.0));
    glow += pick(at + blur * vec2( 0.0,  1.0));
    glow += pick(at + blur * vec2( 0.0, -1.0));
    glow += pick(at + blur * vec2( 1.5,  1.5));
    glow += pick(at + blur * vec2(-1.5,  1.5));
    glow += pick(at + blur * vec2( 1.5, -1.5));
    glow += pick(at + blur * vec2(-1.5, -1.5));
    color = color * 1.05 + glow * 0.045;

    // The corners are darker, and there is always some light on the glass
    float vignette = 1.0 - 0.28 * dot(centered * centered, centered * centered) * 0.5;
    color = color * vignette + vec3(0.012, 0.014, 0.016);

    gl_FragColor = vec4(color * inside, 1.0);
}
`

const crtTexture = "picture"

func newCRTShader() *canvas.Shader {
	shader := canvas.NewShader("izapple2-crt", []byte(crtVersion+crtSource), []byte(crtVersionES+crtSource))
	shader.Textures = map[string]image.Image{}
	return shader
}
