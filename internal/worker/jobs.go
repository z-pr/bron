package worker

import (
	"context"
	"time"
)

const (
	bookingCompleteInterval = 15 * time.Minute
	sessionCleanupInterval  = time.Hour
	linkCleanupInterval     = 30 * time.Minute
	linkExpireInterval      = 15 * time.Minute
	userPurgeInterval       = time.Hour
	sessionRetention        = 10 * 24 * time.Hour
	linkRetention           = 5 * 24 * time.Hour
)

func CompleteExpiredHotelBookings(
	run JobRunFunc,
) Job {
	return jobProducer(
		"complete_expired_hotel_bookings",
		bookingCompleteInterval,
		run,
	)
}

func DeleteExpiredSessions(
	run JobRunFuncDur,
) Job {
	if run == nil {
		panic(fnIsNil)
	}

	fn := func(ctx context.Context) (int64, error) {
		return run(ctx, sessionRetention)
	}

	return jobProducer(
		"delete_expired_sessions",
		sessionCleanupInterval,
		fn,
	)
}

func RevokeExpiredActivationLinks(
	run JobRunFunc,
) Job {
	return jobProducer(
		"revoke_expired_activation_links",
		linkExpireInterval,
		run,
	)
}

func DeleteRevokedActivationLinks(run JobRunFuncDur) Job {
	if run == nil {
		panic(fnIsNil)
	}

	fn := func(ctx context.Context) (int64, error) {
		return run(ctx, linkRetention)
	}

	return jobProducer(
		"delete_revoked_activation_links",
		linkCleanupInterval,
		fn,
	)
}

func PurgeExpiredUsers(run JobRunFunc) Job {
	return jobProducer(
		"purge_expired_users",
		userPurgeInterval,
		run,
	)
}

func jobProducer(
	name string,
	interval time.Duration,
	run JobRunFunc,
) Job {
	if run == nil {
		panic(fnIsNil)
	}

	return Job{
		Name:     name,
		Interval: interval,
		Timeout:  defaultTimeout,
		Run:      run,
	}
}
