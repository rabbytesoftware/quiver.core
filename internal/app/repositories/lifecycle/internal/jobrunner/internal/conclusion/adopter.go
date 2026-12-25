package conclusion

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type Adopter interface {
	IsAdopted(
		job downloadjob.Job,
	) bool
	IsDecided(
		job downloadjob.Job,
	) bool
}
