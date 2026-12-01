package main

// zellijMetadataName: zellij is refused natively on Windows.
func zellijMetadataName(string) (string, bool) { return "", false }
