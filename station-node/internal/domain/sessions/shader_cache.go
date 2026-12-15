package sessions

import (
	"os"
	"path/filepath"
	"strconv"
)

const (
	// containerShaderCacheDir is where the session finds the station's shader cache: in the
	// player's home, which the Steam Linux Runtime shares with the game, under ~/.cache, which
	// the player's data leaves out. Mesa makes its own directory in it.
	containerShaderCacheDir = containerHome + "/.cache/pixel-cloud-shaders"
	// shaderCacheMaxSize is what Mesa keeps of it before it drops the oldest; its own default,
	// 1 GB, is less than one large game compiles.
	shaderCacheMaxSize = "10G"
	// vkd3dCacheDir is vkd3d-proton's part of it, a folder per Steam app: vkd3d-proton keeps one
	// file in the folder it is given, which games would otherwise share.
	vkd3dCacheDir = "vkd3d"
)

// stationShaderCache mounts the station's shader cache in the session and points Mesa at it. The
// compiled code is for this GPU and this image's Mesa only, so it stays with the station
// rather than the player: every session of the station, of any player and any game, reads
// and adds to the one cache, which Mesa keeps safe for processes that share it. Without it
// the cache is in the player's ~/.cache, gone with their directory, and a game compiles its
// shaders anew every session.
//
// A Direct3D 12 game of a Steam app is translated to Vulkan by vkd3d-proton first, which caches
// the translation in the game's folder, an overlay gone with the session; it is pointed at the
// station's cache too. It refuses a cache of another driver or build and merges the writes of
// processes that share one itself.
func (s *Service) stationShaderCache(spec *ContainerSpec, steamAppID uint32) error {
	if err := s.makeSessionDirs(s.cfg.ShaderCacheDir); err != nil {
		return err
	}

	spec.Mounts = append(spec.Mounts, Mount{Source: s.cfg.ShaderCacheDir, Target: containerShaderCacheDir})
	spec.Env["MESA_SHADER_CACHE_DIR"] = containerShaderCacheDir
	spec.Env["MESA_SHADER_CACHE_MAX_SIZE"] = shaderCacheMaxSize

	if steamAppID == 0 {
		return nil
	}

	app := strconv.FormatUint(uint64(steamAppID), 10)
	if err := s.makeSessionDirs(filepath.Join(s.cfg.ShaderCacheDir, vkd3dCacheDir), filepath.Join(s.cfg.ShaderCacheDir, vkd3dCacheDir, app)); err != nil {
		return err
	}

	spec.Env["VKD3D_SHADER_CACHE_PATH"] = containerShaderCacheDir + "/" + vkd3dCacheDir + "/" + app

	return nil
}

// makeShaderCacheMountpoint makes the directory the cache is mounted on in the player's
// directory: docker would make it, and ~/.cache with it, as root, which the game then cannot
// write.
func (s *Service) makeShaderCacheMountpoint(userDir string) error {
	if s.cfg.ShaderCacheDir == "" {
		return nil
	}

	cache := filepath.Join(userDir, ".cache")
	for _, dir := range []string{cache, filepath.Join(cache, filepath.Base(containerShaderCacheDir))} {
		//nolint:gosec // G301: the player's directory is shared with the game user's group
		if err := os.Mkdir(dir, 0o770); err != nil && !os.IsExist(err) {
			return err
		}
	}

	return nil
}
