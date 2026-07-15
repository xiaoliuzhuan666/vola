package api

import (
	"context"

	"github.com/agi-bar/vola/internal/services"
)

func saveLocalContextFTSIndex(ctx context.Context, taskID string, index *localKnowledgeIndexResponse) error {
	if index == nil {
		return nil
	}
	docs := make([]services.LocalContextDocument, 0, len(index.Documents))
	for _, doc := range index.Documents {
		docs = append(docs, services.LocalContextDocument{
			Path:        doc.Path,
			Title:       doc.Title,
			ProjectName: doc.ProjectName,
			ProjectPath: doc.ProjectPath,
			Category:    doc.Category,
			Summary:     doc.Summary,
			Excerpt:     doc.Excerpt,
			Concepts:    append([]string{}, doc.Concepts...),
			Headings:    append([]string{}, doc.Headings...),
			UpdatedAt:   doc.UpdatedAt,
			SizeBytes:   doc.SizeBytes,
		})
	}
	return services.NewLocalContextService().SaveIndex(ctx, taskID, docs)
}

func searchLocalContextFTS(ctx context.Context, req localContextSearchRequest, limit int) ([]localContextSearchResult, string, error) {
	results, taskID, err := services.NewLocalContextService().Search(ctx, services.LocalContextSearchRequest{
		Query:    req.Query,
		Limit:    limit,
		Project:  req.Project,
		Category: req.Category,
	})
	if err != nil {
		return nil, "", err
	}
	out := make([]localContextSearchResult, 0, len(results))
	for _, result := range results {
		out = append(out, localContextSearchResult{
			Path:        result.Path,
			Title:       result.Title,
			ProjectName: result.ProjectName,
			ProjectPath: result.ProjectPath,
			Category:    result.Category,
			Score:       result.Score,
			Snippet:     result.Snippet,
			Concepts:    append([]string{}, result.Concepts...),
			Headings:    append([]string{}, result.Headings...),
			UpdatedAt:   result.UpdatedAt,
			SizeBytes:   result.SizeBytes,
		})
	}
	return out, taskID, nil
}
