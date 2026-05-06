package service

func storageProviderName(storage DocumentStorage) string {
	switch storage.(type) {
	case *GCSDocumentStorage:
		return "gcs"
	case *LocalDocumentStorage:
		return "local"
	default:
		return "unknown"
	}
}
