#!/usr/bin/env bash
# Launches Chocolate Doom with Freedoom inside the software session display.
set -euo pipefail

WIDTH="${WIDTH:-1280}"
HEIGHT="${HEIGHT:-720}"

# FREEDOOM_IWAD and CHOCOLATE_DOOM are for tests: the image has both in place.
IWAD="${FREEDOOM_IWAD:-}"
[ -n "$IWAD" ] || for candidate in \
    /usr/share/doom/freedoom2.wad \
    /usr/share/games/doom/freedoom2.wad \
    /usr/share/freedoom/freedoom2.wad \
    /usr/share/doom/freedoom1.wad \
    /usr/share/games/doom/freedoom1.wad \
    /usr/share/freedoom/freedoom1.wad; do
    if [ -f "$candidate" ]; then
        IWAD="$candidate"
        break
    fi
done

if [ -z "$IWAD" ]; then
    IWAD="$(find /usr/share -maxdepth 4 -type f \( -iname 'freedoom2.wad' -o -iname 'freedoom1.wad' \) | sort | head -n 1)"
fi

if [ -z "$IWAD" ] || [ ! -f "$IWAD" ]; then
    echo "[freedoom] Freedoom IWAD not found under /usr/share" >&2
    exit 1
fi

cfg_dir="$HOME/.local/share/chocolate-doom"
mkdir -p "$cfg_dir"

# Pre-seed modern WASD + mouse + gamepad defaults when starting a clean profile.
if [ ! -f "$cfg_dir/default.cfg" ]; then
    cat >"$cfg_dir/default.cfg" <<'EOF'
mouse_sensitivity             5
sfx_volume                    8
music_volume                  8
show_messages                 1
key_right                     77
key_left                      75
key_up                        17
key_down                      31
key_strafeleft                30
key_straferight               32
key_fire                      29
key_use                       57
key_strafe                    56
key_speed                     54
use_mouse                     1
mouseb_fire                   0
mouseb_strafe                 1
mouseb_forward                -1
use_joystick                  1
joyb_fire                     0
joyb_strafe                   1
joyb_use                      3
joyb_speed                    2
screenblocks                  10
detaillevel                   0
snd_channels                  8
snd_musicdevice               3
snd_sfxdevice                 3
usegamma                      0
EOF
fi

# Chocolate Doom takes its joystick only by the GUID in its config, and the station's virtual pad
# carries the ids of the player's own pad: the GUID is found anew at every start.
pad_index=0
pad_guid=""
read -r pad_index pad_guid < <(python3 /opt/pixel-cloud/joystick-guid.py 2>/dev/null) || true
echo "[freedoom] gamepad: ${pad_guid:-none} (index ${pad_index:-0})"

if [ ! -f "$cfg_dir/chocolate-doom.cfg" ]; then
    cat >"$cfg_dir/chocolate-doom.cfg" <<EOF
autoadjust_video_settings     0
fullscreen                    1
aspect_ratio_correct          1
integer_scaling               0
vga_porch_flash               0
window_width                  $WIDTH
window_height                 $HEIGHT
fullscreen_width              0
fullscreen_height             0
force_software_renderer       1
max_scaling_buffer_pixels     16000000
startup_delay                 0
show_endoom                   0
show_diskicon                 1
png_screenshots               1
grabmouse                     1
novert                        1
mouse_acceleration            2.000000
mouse_threshold               10
use_gamepad                   0
joystick_guid                 "${pad_guid}"
joystick_index                ${pad_index:-0}
joystick_x_axis               3
joystick_x_invert             0
joystick_y_axis               1
joystick_y_invert             0
joystick_strafe_axis          0
joystick_strafe_invert        0
joystick_look_axis            -1
joystick_look_invert          0
joystick_physical_button0     0
joystick_physical_button1     1
joystick_physical_button2     2
joystick_physical_button3     3
joystick_physical_button4     4
joystick_physical_button5     5
joystick_physical_button6     6
joystick_physical_button7     7
joystick_physical_button8     8
joystick_physical_button9     9
joystick_physical_button10    10
joyb_strafeleft               4
joyb_straferight              5
joyb_menu_activate            7
joyb_toggle_automap           6
joyb_prevweapon               -1
joyb_nextweapon               -1
EOF
fi

exec "${CHOCOLATE_DOOM:-/usr/bin/chocolate-doom}" \
    -iwad "$IWAD" \
    -fullscreen \
    -width "$WIDTH" \
    -height "$HEIGHT" \
    -nogui
