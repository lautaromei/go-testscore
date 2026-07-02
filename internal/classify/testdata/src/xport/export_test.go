package xport // want "sut: pkg=xport whitebox=false"

// InternalThing exposes an unexported symbol to the external test package
// without itself containing any TestXxx function: the legitimate export_test
// pattern that must NOT be classified as white-box.
var InternalThing = internalThing
