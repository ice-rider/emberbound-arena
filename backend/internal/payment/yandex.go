package payment

import "context"

// YandexGamesDonatAdapter is deliberately inert until an external integrator
// supplies a trusted server verifier. No credentials, network or SDK in v1.
type YandexGamesDonatAdapter struct{ ServerVerifier PaymentProvider }

const YandexGames = "yandex-games"

func (a YandexGamesDonatAdapter) Verify(ctx context.Context, key Key) (Observation, error) {
	if key.Provider != YandexGames {
		return Observation{}, Unverified
	}
	if a.ServerVerifier == nil {
		return Observation{}, Unavailable
	}
	return a.ServerVerifier.Verify(ctx, key)
}
