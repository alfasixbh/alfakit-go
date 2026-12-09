package alfakit

// CustomWidget is a widget rendered by a frontend component registered with
// `createAlfakit({ components })`, given props computed on the server (`View` in the schema
// contract):
//
//	alfakit.NewCustomWidget("sales-map", "SalesMap").ColumnSpan(2).ViewData(func(ctx *alfakit.WidgetContext) (alfakit.Map, error) {
//		return alfakit.Map{"regions": alfakit.Map{"north": 3}}, nil
//	})
type CustomWidget struct {
	widgetBase[*CustomWidget]
	component string
	viewData  func(ctx *WidgetContext) (Map, error)
}

// NewCustomWidget is a widget rendered by the frontend component; it spans one column.
func NewCustomWidget(id, component string) *CustomWidget {
	w := &CustomWidget{component: component}
	w.widgetBase = newWidgetBase(w, id, 1)
	return w
}

// ViewData computes the component's props per request.
func (w *CustomWidget) ViewData(data func(ctx *WidgetContext) (Map, error)) *CustomWidget {
	w.viewData = data
	return w
}

// WidgetType is "View".
func (w *CustomWidget) WidgetType() string { return "View" }

// ViewComponent is the registered frontend component.
func (w *CustomWidget) ViewComponent() string { return w.component }

// Props are the component's props (`[]` when there are none, as PHP sends them).
func (w *CustomWidget) Props(ctx *WidgetContext) (Map, error) {
	var data Map
	if w.viewData != nil {
		var err error
		if data, err = w.viewData(ctx); err != nil {
			return nil, err
		}
	}
	if len(data) == 0 {
		return Map{"props": []any{}}, nil
	}
	return Map{"props": data}, nil
}
