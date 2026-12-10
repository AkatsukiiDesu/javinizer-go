package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/afero"

	"github.com/javinizer/javinizer-go/internal/models"
)

const (
	// MaxSkippedFiles is the maximum number of skipped file paths to store
	// to prevent unbounded memory growth when scanning directories with millions of non-video files
	MaxSkippedFiles = 1000
)

// Scanner finds video files based on configuration
type Scanner struct {
	fs     afero.Fs
	config *Config
	extSet map[string]struct{}
}

// NewScanner returns a Scanner that selects files matching the configured extensions and exclude patterns.
func NewScanner(fs afero.Fs, cfg *Config) *Scanner {
	extSet := make(map[string]struct{}, len(cfg.Extensions))
	for _, ext := range cfg.Extensions {
		extSet[strings.ToLower(ext)] = struct{}{}
	}
	return &Scanner{
		fs:     fs,
		config: cfg,
		extSet: extSet,
	}
}

// lstatInfo returns file info without following symlinks when the filesystem supports it.
func (s *Scanner) lstatInfo(path string) (os.FileInfo, error) {
	if lstater, ok := s.fs.(afero.Lstater); ok {
		info, _, err := lstater.LstatIfPossible(path)
		return info, err
	}
	return s.fs.Stat(path)
}

// trackSkipped records a skipped path while capping stored paths to MaxSkippedFiles.
func trackSkipped(result *ScanResult, path string) {
	result.SkippedCount++
	if len(result.Skipped) < MaxSkippedFiles {
		result.Skipped = append(result.Skipped, path)
	}
}

// FileInfo was eliminated — ScanResult.Files is now []models.FileMatchInfo.
// The scanner populates FileMatchInfo directly, removing the need for ToFileMatchInfo().

// ScanResult contains the results of a directory scan
type ScanResult struct {
	Files        []models.FileMatchInfo // Matched video files
	Skipped      []string               // Sample of skipped files (capped at MaxSkippedFiles)
	SkippedCount int                    // Total count of skipped files
	Errors       []error                // Errors encountered during scan
	LimitReached bool                   // Whether max file limit was reached
	TimedOut     bool                   // Whether scan timed out
	TotalScanned int                    // Total number of files scanned before limit/timeout
}

// Scan recursively scans a directory for video files (no limits)
func (s *Scanner) Scan(rootPath string) (*ScanResult, error) {
	// Call ScanWithLimits with no limits (context.Background(), maxFiles = 0)
	return s.ScanWithLimits(context.Background(), rootPath, 0)
}

// ScanWithLimits recursively scans a directory for video files with timeout and file count limits
// maxFiles = 0 means no limit
func (s *Scanner) ScanWithLimits(ctx context.Context, rootPath string, maxFiles int) (*ScanResult, error) {
	return s.ScanWithFilter(ctx, rootPath, maxFiles, "")
}

// ScanWithFilter recursively scans a directory for video files with timeout, file count limits, and optional name filter
// maxFiles = 0 means no limit
// filter = "" means no filter; otherwise, only directories/files containing the filter string (case-insensitive) are processed
func (s *Scanner) ScanWithFilter(ctx context.Context, rootPath string, maxFiles int, filter string) (*ScanResult, error) {
	result := &ScanResult{
		Files:   make([]models.FileMatchInfo, 0),
		Skipped: make([]string, 0),
		Errors:  make([]error, 0),
	}

	// Ensure path is absolute
	absPath, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, err
	}

	// Verify path exists
	if _, err := s.fs.Stat(absPath); err != nil {
		return nil, err
	}

	// Skip symlink roots entirely to avoid following links outside the scan boundary.
	rootInfo, err := s.lstatInfo(absPath)
	if err != nil {
		return nil, err
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		trackSkipped(result, absPath)
		return result, nil
	}

	filterLower := strings.ToLower(filter)

	select {
	case <-ctx.Done():
		result.TimedOut = true
		return result, nil
	default:
	}

	fileCount := 0
	_ = s.walkDirEntry(absPath, fs.FileInfoToDirEntry(rootInfo), func(path string, d os.DirEntry, err error) error {
		fileCount++
		if fileCount%100 == 0 {
			select {
			case <-ctx.Done():
				result.TimedOut = true
				return filepath.SkipAll
			default:
			}
		}

		if err != nil {
			result.Errors = append(result.Errors, err)
			return nil // Continue scanning
		}

		// Symlinks are detected from the directory entry itself, which on the real
		// filesystem costs no extra syscall (a per-entry lstat doubles metadata
		// round-trips, which is painful on NAS/SMB). Symlinks are never followed.
		if d.Type()&os.ModeSymlink != 0 {
			trackSkipped(result, path)
			return nil
		}

		// For directories: prune excluded trees (never descend into them). Always
		// process the root. The name filter applies to files only.
		if d.IsDir() {
			if path != absPath && matchesAny(s.config.ExcludeDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		if filterLower != "" {
			fileName := strings.ToLower(d.Name())
			if !strings.Contains(fileName, filterLower) {
				result.SkippedCount++
				return nil
			}
		}

		// Cheap name-only rules first (extension, exclude patterns): non-video
		// files — usually the bulk of a library tree — are rejected here without
		// ever touching file metadata.
		if !s.passesNameRules(path) {
			result.TotalScanned++
			trackSkipped(result, path)
			return nil
		}

		// Only candidate videos pay for metadata; the same info feeds both the
		// size gate and the recorded Size/ModTime. A file whose metadata cannot
		// be read is reported as an error and is not counted as scanned. (For
		// virtual filesystems the walker already holds it, so this is free.)
		info, statErr := d.Info()
		if statErr != nil {
			result.Errors = append(result.Errors, statErr)
			return nil
		}
		result.TotalScanned++
		if info.Mode()&os.ModeSymlink != 0 {
			trackSkipped(result, path)
			return nil
		}
		if !s.passesSize(info.Size()) {
			trackSkipped(result, path)
			return nil
		}

		result.Files = append(result.Files, models.FileMatchInfo{
			Path:      path,
			Name:      d.Name(),
			Extension: filepath.Ext(path),
			Size:      info.Size(),
			ModTime:   info.ModTime(),
		})

		// Check if we've reached the file limit
		if maxFiles > 0 && len(result.Files) >= maxFiles {
			result.LimitReached = true
			return filepath.SkipAll // Stop walking
		}

		return nil
	})

	return result, nil
}

// walkDirEntry is filepath.WalkDir over the scanner's filesystem. Entry types
// come from the directory listing, so no per-entry stat is needed. SkipDir
// returned for a directory prunes just that directory.
func (s *Scanner) walkDirEntry(path string, d os.DirEntry, fn fs.WalkDirFunc) error {
	if err := fn(path, d, nil); err != nil {
		if d.IsDir() && errors.Is(err, filepath.SkipDir) {
			return nil
		}
		return err
	}
	if !d.IsDir() {
		return nil
	}
	entries, err := s.readDirEntries(path)
	if err != nil {
		return fn(path, d, err)
	}
	_, isOsFs := s.fs.(*afero.OsFs)
	for _, entry := range entries {
		child := filepath.Join(path, entry.Name())
		if !isOsFs {
			// A virtual filesystem's listing may not report symlinks, so lstat.
			info, err := s.lstatInfo(child)
			if err != nil {
				if err := fn(child, entry, err); err != nil {
					return err
				}
				continue
			}
			entry = fs.FileInfoToDirEntry(info)
		}
		if err := s.walkDirEntry(child, entry, fn); err != nil {
			return err
		}
	}
	return nil
}

// readDirEntries lists a directory sorted by name. The real filesystem uses
// os.ReadDir, which unlike afero.ReadDir does not stat every entry.
func (s *Scanner) readDirEntries(path string) ([]os.DirEntry, error) {
	if _, ok := s.fs.(*afero.OsFs); ok {
		return os.ReadDir(path)
	}
	infos, err := afero.ReadDir(s.fs, path)
	if err != nil {
		return nil, err
	}
	entries := make([]os.DirEntry, len(infos))
	for i, info := range infos {
		entries[i] = fs.FileInfoToDirEntry(info)
	}
	return entries, nil
}

// ScanSingle scans a single file or directory (non-recursive)
//
// WARNING: This method has a TOCTOU vulnerability. Between path validation and
// the internal Stat/ReadDir calls, the path could be replaced with a symlink.
// For TOCTOU-safe scanning, use ScanSingleFromHandle with a pre-validated
// directory handle from ValidateAndOpenPath.
func (s *Scanner) ScanSingle(path string) (*ScanResult, error) {
	result := &ScanResult{
		Files:   make([]models.FileMatchInfo, 0),
		Skipped: make([]string, 0),
		Errors:  make([]error, 0),
	}

	// Get absolute path
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	// Detect and skip symlinks without following their targets.
	lstatInfo, err := s.lstatInfo(absPath)
	if err != nil {
		return nil, err
	}
	if lstatInfo.Mode()&os.ModeSymlink != 0 {
		trackSkipped(result, absPath)
		return result, nil
	}

	// Check if it's a file or directory
	info, err := s.fs.Stat(absPath)
	if err != nil {
		return nil, err
	}

	if info.IsDir() {
		// Scan directory (non-recursive)
		entries, err := afero.ReadDir(s.fs, absPath)
		if err != nil {
			return nil, err
		}

		for _, entry := range entries {
			fullPath := filepath.Join(absPath, entry.Name())

			entryInfo, err := s.lstatInfo(fullPath)
			if err != nil {
				result.Errors = append(result.Errors, err)
				continue
			}

			if entryInfo.IsDir() {
				continue
			}

			if entryInfo.Mode()&os.ModeSymlink != 0 {
				trackSkipped(result, fullPath)
				continue
			}

			if s.shouldIncludeFile(fullPath, nil) {
				fmi := models.FileMatchInfo{
					Path:      fullPath,
					Name:      entryInfo.Name(),
					Extension: filepath.Ext(fullPath),
					Size:      entryInfo.Size(),
					ModTime:   entryInfo.ModTime(),
				}

				result.Files = append(result.Files, fmi)
			} else {
				trackSkipped(result, fullPath)
			}
		}
	} else {
		// Single file
		if s.shouldIncludeFile(absPath, nil) {
			fmi := models.FileMatchInfo{
				Path:      absPath,
				Name:      info.Name(),
				Extension: filepath.Ext(absPath),
				Size:      info.Size(),
				ModTime:   info.ModTime(),
			}

			result.Files = append(result.Files, fmi)
		} else {
			trackSkipped(result, absPath)
		}
	}

	return result, nil
}

// ScanSingleFromHandle scans an open directory handle (non-recursive, TOCTOU-safe).
//
// This is the TOCTOU-safe version of ScanSingle. It reads directory entries
// directly from the provided file handle, preventing symlink swap attacks
// between validation and scanning.
//
// The canonicalPath is used for recording paths in the returned FileMatchInfo
// structures. It should be the absolute, symlink-resolved path that was
// validated before opening the handle.
//
// The caller retains ownership of the file handle and must close it after
// this call returns.
func (s *Scanner) ScanSingleFromHandle(dir *os.File, canonicalPath string) (*ScanResult, error) {
	result := &ScanResult{
		Files:   make([]models.FileMatchInfo, 0),
		Skipped: make([]string, 0),
		Errors:  make([]error, 0),
	}

	// Guard against nil directory handle
	if dir == nil {
		return nil, errors.New("ScanSingleFromHandle: nil directory handle")
	}

	// Read directory entries directly from the open handle (TOCTOU-safe)
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		fullPath := filepath.Join(canonicalPath, entry.Name())

		// Get file info without following symlinks
		info, err := entry.Info()
		if err != nil {
			result.Errors = append(result.Errors, err)
			continue
		}

		// Skip directories (non-recursive scan)
		if info.IsDir() {
			continue
		}

		// Skip symlinks (security policy)
		if info.Mode()&os.ModeSymlink != 0 {
			trackSkipped(result, fullPath)
			continue
		}

		if s.shouldIncludeFile(fullPath, entry) {
			fmi := models.FileMatchInfo{
				Path:      fullPath,
				Name:      info.Name(),
				Extension: filepath.Ext(fullPath),
				Size:      info.Size(),
				ModTime:   info.ModTime(),
			}
			result.Files = append(result.Files, fmi)
		} else {
			trackSkipped(result, fullPath)
		}
	}

	return result, nil
}

// matchesAny reports whether name matches any glob; invalid globs never match.
func matchesAny(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if matched, err := filepath.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}

// passesNameRules applies the rules that need only the file name: a configured
// extension and no matching exclude pattern. No filesystem access.
func (s *Scanner) passesNameRules(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if _, hasValidExt := s.extSet[ext]; !hasValidExt {
		return false
	}
	return !matchesAny(s.config.ExcludePatterns, filepath.Base(path))
}

// passesSize applies the configured minimum size to an already-known size.
func (s *Scanner) passesSize(size int64) bool {
	if s.config.MinSizeMB <= 0 {
		return true
	}
	return size >= int64(s.config.MinSizeMB)*1024*1024
}

// shouldIncludeFile checks if a file should be included based on configuration.
// entry may be nil, in which case the size (only needed when MinSizeMB > 0) is
// read through the scanner's filesystem.
func (s *Scanner) shouldIncludeFile(path string, entry os.DirEntry) bool {
	if !s.passesNameRules(path) {
		return false
	}
	if s.config.MinSizeMB <= 0 {
		return true
	}

	var size int64
	if entry != nil {
		if info, err := entry.Info(); err == nil {
			size = info.Size()
		}
	} else if info, err := s.fs.Stat(path); err == nil {
		size = info.Size()
	}
	return s.passesSize(size)
}

// Filter filters a list of files based on configuration
func (s *Scanner) Filter(files []string) []models.FileMatchInfo {
	result := make([]models.FileMatchInfo, 0)

	for _, path := range files {
		info, err := s.lstatInfo(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}

		if !s.shouldIncludeFile(path, nil) {
			continue
		}

		fmi := models.FileMatchInfo{
			Path:      path,
			Name:      info.Name(),
			Extension: filepath.Ext(path),
			Size:      info.Size(),
			ModTime:   info.ModTime(),
		}

		result = append(result, fmi)
	}

	return result
}
