package cloud

import (
	"context"
	"errors"
	"time"

	"github.com/westng/StudioX-Desktop/internal/domain"
)

// TicketLeaseProvider adapts Cloud media tickets to the platform-independent reader contract.
type TicketLeaseProvider struct {
	client     *Client
	authorizer domain.CatalogAuthorizer
}

func NewTicketLeaseProvider(client *Client, authorizer domain.CatalogAuthorizer) (*TicketLeaseProvider, error) {
	if client == nil || authorizer == nil {
		return nil, &Error{Code: ErrorInvalidConfig, Message: "ticket lease dependencies are required"}
	}
	return &TicketLeaseProvider{client: client, authorizer: authorizer}, nil
}

// Authorize also runs after I/O. A final 401 or account switch may clear
// the session while an already issued ticket is still valid at the node.
func (p *TicketLeaseProvider) Authorize(file domain.AuthorizedFile) error {
	if session, ok := p.client.tokens.(interface{ SubjectID() string }); ok && session.SubjectID() != file.SubjectID {
		return domain.ErrCatalogAuthorization
	}
	return p.authorizer.Authorize(file)
}

func (p *TicketLeaseProvider) Acquire(ctx context.Context, file domain.AuthorizedFile) (domain.ReadLease, error) {
	if p == nil || p.client == nil {
		return domain.ReadLease{}, domain.ErrSourceUnavailable
	}
	if err := file.Validate(); err != nil {
		return domain.ReadLease{}, domain.ErrInvalidIdentity
	}
	if err := p.Authorize(file); err != nil {
		return domain.ReadLease{}, domain.ErrCatalogAuthorization
	}
	request := TicketRequest{
		SubjectID: file.SubjectID, MaterialID: file.MaterialID, VersionID: file.VersionID,
		SizeBytes: file.SizeBytes, ContentDigest: file.ContentDigest,
		ReadBinding: file.ReadBinding.ValueForExchange(),
	}
	ticket, err := p.client.IssueMediaTicket(ctx, request)
	if err != nil {
		return domain.ReadLease{}, mapTicketError(err)
	}
	if ticket.SubjectID != file.SubjectID || ticket.MaterialID != file.MaterialID ||
		ticket.VersionID != file.VersionID || ticket.SizeBytes != file.SizeBytes ||
		ticket.ContentDigest != file.ContentDigest || ticket.ReadBinding != request.ReadBinding ||
		ticket.ReadURI == nil {
		return domain.ReadLease{}, domain.ErrLeaseMismatch
	}
	if err := p.Authorize(file); err != nil {
		return domain.ReadLease{}, domain.ErrCatalogAuthorization
	}
	lease := domain.ReadLease{
		SubjectID: file.SubjectID, CatalogGeneration: file.CatalogGeneration,
		MaterialID: file.MaterialID, VersionID: file.VersionID, SizeBytes: file.SizeBytes,
		ContentDigest: file.ContentDigest, ReadBinding: file.ReadBinding,
		ReadURL: ticket.ReadURI, ExpiresAt: time.Unix(ticket.ExpiresAt, 0),
	}
	if err := lease.ValidateFor(file, p.client.now()); err != nil {
		return domain.ReadLease{}, err
	}
	return lease, nil
}

func mapTicketError(err error) error {
	var cloudError *Error
	if !errors.As(err, &cloudError) {
		return err
	}
	switch cloudError.Code {
	case ErrorUnauthorized, ErrorForbidden, ErrorTicketMismatch:
		return domain.ErrReadRevoked
	case ErrorTicketExpired:
		return domain.ErrLeaseExpired
	case ErrorTicketProxyPreview:
		return domain.ErrSourceProtocol
	case ErrorPreviewPreparing, ErrorPreviewUnavailable, ErrorNotFound:
		return domain.ErrSourceUnavailable
	default:
		return err
	}
}
