package traceid

import (
	"context"

	"github.com/rs/xid"
	"google.golang.org/grpc/metadata"
)

const (
	// ClientRequestID - идентификатор для трасировки запроса через все сервисы.
	// Задаётся клиентом для возможности отследить свой запрос.
	// Является полем grpc metadata
	ClientRequestID = "client-request-id"
)

func ToOutgoingContext(ctx context.Context) context.Context {
	traceRequestID := xid.New().String()
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		md = make(metadata.MD)
	}
	xs := md.Get(ClientRequestID)
	if len(xs) == 0 {
		xs = []string{traceRequestID}
	} else {
		xs = append(xs, traceRequestID)
	}
	md.Set(ClientRequestID, xs...)
	return metadata.NewOutgoingContext(ctx, md)
}

func FromOutgoingContext(ctx context.Context) string {
	md, _ := metadata.FromOutgoingContext(ctx)
	xs := md.Get(ClientRequestID)
	if len(xs) == 0 {
		return ""
	}
	return xs[0]
}
