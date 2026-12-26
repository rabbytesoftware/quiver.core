package yielding

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

const (
	aside      = ".quiver-yielded"
	folderMode = 0o750
)

type Yielding struct {
	claimants []models.Claimant
	folders   models.Folders
	rename    func(
		from string,
		to string,
	) error
}

func New(
	claimants []models.Claimant,
	folders models.Folders,
	rename func(
		from string,
		to string,
	) error,
) *Yielding {
	return &Yielding{claimants: claimants, folders: folders, rename: rename}
}

func (y *Yielding) SetAside(
	ctx context.Context,
	l models.Layout,
	owner models.Claim,
) error {
	claimed, err := y.claimed(l, owner)
	if err != nil {
		return err
	}
	folders, err := y.folders.ClaimedFolders(l, owner)
	if err != nil {
		return err
	}
	if err := y.setFoldersAside(ctx, owner.Workdir, folders); err != nil {
		return err
	}
	for _, loc := range claimed {
		if err := y.setAside(l, owner.Workdir, loc); err != nil {
			return fmt.Errorf("set %s aside: %w", loc, err)
		}
	}
	return nil
}

func (y *Yielding) places(
	l models.Layout,
) (all []string) {
	for _, claimant := range y.claimants {
		all = append(all, claimant.Places(l)...)
	}
	return all
}

func (y *Yielding) claimed(
	l models.Layout,
	claim models.Claim,
) (all []string, err error) {
	for _, claimant := range y.claimants {
		found, err := claimant.Claimed(l, claim)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

func (y *Yielding) setAside(
	l models.Layout,
	workdir string,
	loc string,
) error {
	place := strconv.Itoa(slices.Index(y.places(l), filepath.Dir(loc)))
	root := filepath.Join(workdir, aside, place)
	if err := os.MkdirAll(root, folderMode); err != nil {
		return err
	}
	kept, err := os.MkdirTemp(root, "")
	if err != nil {
		return err
	}
	return y.move(loc, filepath.Join(kept, filepath.Base(loc)))
}

func (y *Yielding) GiveBack(
	ctx context.Context,
	l models.Layout,
	workdir string,
	from []models.Claim,
) error {
	if isThere, err := exists(filepath.Join(workdir, aside)); err != nil || !isThere {
		return err
	}
	takers, err := y.takers(l, from)
	if err != nil {
		return err
	}
	failures := []error{y.putBack(ctx, l, workdir, from)}
	for i, place := range slices.Backward(y.places(l)) {
		failures = append(failures, y.giveBackTo(l, workdir, place, filepath.Join(workdir, aside, strconv.Itoa(i)), takers)...)
	}
	return worstOf(failures)
}

func worstOf(
	failures []error,
) error {
	broken := slices.DeleteFunc(slices.Clone(failures), func(failure error) bool { return errors.Is(failure, ErrTaken) })
	if err := errors.Join(broken...); err != nil {
		return err
	}
	return errors.Join(failures...)
}

func (y *Yielding) takers(
	l models.Layout,
	from []models.Claim,
) (map[string]string, error) {
	takers := map[string]string{}
	for _, claim := range from {
		claimed, err := y.claimed(l, claim)
		if err != nil {
			return nil, err
		}
		maps.Copy(takers, heldBy(claim.Workdir, claimed))
	}
	return takers, nil
}

func heldBy(
	workdir string,
	locations []string,
) map[string]string {
	held := make(map[string]string, len(locations))
	for _, loc := range locations {
		held[loc] = workdir
	}
	return held
}

func (y *Yielding) giveBackTo(
	l models.Layout,
	workdir string,
	place string,
	kept string,
	takers map[string]string,
) (failures []error) {
	entries, err := entriesIn(kept)
	if err != nil {
		return []error{err}
	}
	for _, entry := range entries {
		failures = append(failures, y.giveBack(l, workdir, entry, filepath.Join(place, filepath.Base(entry)), takers))
	}
	return failures
}

func entriesIn(
	kept string,
) (entries []string, err error) {
	folders, err := pathsIn(kept)
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		inside, err := pathsIn(folder)
		if err != nil {
			return nil, err
		}
		entries = append(entries, inside...)
	}
	return entries, nil
}

func pathsIn(
	folder string,
) (paths []string, err error) {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	for _, entry := range entries {
		paths = append(paths, filepath.Join(folder, entry.Name()))
	}
	return paths, err
}

func (y *Yielding) giveBack(
	l models.Layout,
	workdir string,
	entry string,
	loc string,
	takers map[string]string,
) error {
	isAppAside, err := y.isAppAside(l, workdir, entry)
	if err != nil {
		return fmt.Errorf("give %s back: %w", loc, err)
	}
	if isAppAside {
		return fmt.Errorf("give %s back before its app: %w", loc, ErrTaken)
	}
	isBack, err := isSame(entry, loc)
	if err != nil {
		return fmt.Errorf("give %s back: %w", loc, err)
	}
	if isBack {
		return os.RemoveAll(filepath.Dir(entry))
	}
	if err := y.makeFree(l, loc, takers); err != nil {
		return fmt.Errorf("give %s back: %w", loc, err)
	}
	if err := y.move(entry, loc); err != nil {
		return fmt.Errorf("give %s back: %w", loc, err)
	}
	return os.Remove(filepath.Dir(entry))
}

func (y *Yielding) makeFree(
	l models.Layout,
	loc string,
	takers map[string]string,
) error {
	isHeld, err := exists(loc)
	if err != nil || !isHeld {
		return err
	}
	taker, isTaken := takers[loc]
	if !isTaken {
		return ErrTaken
	}
	if err := y.setLinksAside(l, loc, taker, takers); err != nil {
		return err
	}
	return y.setAside(l, taker, loc)
}

func exists(
	path string,
) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func Forget(
	workdir string,
) error {
	return os.RemoveAll(filepath.Join(workdir, aside))
}
