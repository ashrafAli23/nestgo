package di

import (
	"fmt"
	"reflect"

	core "github.com/ashrafAli23/nestgo/core"
	"go.uber.org/fx"
)

// Option is an application option. It is fx.Option, so raw fx options can be
// mixed in wherever a di.Option is accepted.
type Option = fx.Option

// Module groups options under a name (NestJS @Module).
//
//	var Module = di.Module("users",
//	    di.Controller(NewUserController),
//	    di.Service(NewUserService),
//	)
func Module(name string, opts ...Option) Option { return fx.Module(name, opts...) }

// Supply provides already-constructed values (a *sql.DB, a config struct).
func Supply(values ...any) Option { return fx.Supply(values...) }

// Invoke runs functions at startup with their parameters injected.
func Invoke(fns ...any) Option { return fx.Invoke(fns...) }

// Controller registers a controller constructor. The controller's routes are
// registered automatically, and if it implements OnModuleInit/OnModuleDestroy
// those hooks run too.
func Controller(ctor any) Option { return fx.Provide(AsController(ctor)) }

var (
	errorType     = reflect.TypeOf((*error)(nil)).Elem()
	initType      = reflect.TypeOf((*core.OnModuleInit)(nil)).Elem()
	destroyType   = reflect.TypeOf((*core.OnModuleDestroy)(nil)).Elem()
	lifecycleType = reflect.TypeOf((*fx.Lifecycle)(nil)).Elem()
)

// Service registers a service constructor — a func returning (T) or
// (T, error). T is injectable by its concrete type, and exactly one instance
// is created. If T implements core.OnModuleInit and/or core.OnModuleDestroy,
// the hooks are registered automatically (NestJS @Injectable + OnModuleInit);
// such services are constructed eagerly at startup.
//
// Service panics on an invalid constructor, like fx does for its own inputs.
func Service(ctor any) Option {
	t := reflect.TypeOf(ctor)
	if t == nil || t.Kind() != reflect.Func || t.NumOut() < 1 || t.NumOut() > 2 {
		panic(fmt.Sprintf("di.Service: constructor must be a func returning (T) or (T, error), got %T", ctor))
	}
	if t.NumOut() == 2 && t.Out(1) != errorType {
		panic(fmt.Sprintf("di.Service: second return value must be error, got %s", t.Out(1)))
	}
	out := t.Out(0)
	opts := []fx.Option{fx.Provide(ctor)}

	if out.Implements(initType) {
		// Provide the service as core.OnModuleInit via a wrapper that extracts the instance
		wrapperType := reflect.FuncOf([]reflect.Type{out}, []reflect.Type{initType}, false)
		wrapper := reflect.MakeFunc(wrapperType, func(args []reflect.Value) []reflect.Value {
			return args[0:1]
		})
		opts = append(opts, fx.Provide(fx.Annotate(
			wrapper.Interface(),
			fx.ResultTags(`group:"lifecycle_init"`),
		)))
	}

	if out.Implements(destroyType) {
		// Provide the service as core.OnModuleDestroy via a wrapper that extracts the instance
		wrapperType := reflect.FuncOf([]reflect.Type{out}, []reflect.Type{destroyType}, false)
		wrapper := reflect.MakeFunc(wrapperType, func(args []reflect.Value) []reflect.Value {
			return args[0:1]
		})
		opts = append(opts, fx.Provide(fx.Annotate(
			wrapper.Interface(),
			fx.ResultTags(`group:"lifecycle_destroy"`),
		)))
	}

	return fx.Options(opts...)
}
