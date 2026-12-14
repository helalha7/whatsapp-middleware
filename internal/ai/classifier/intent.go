package classifier

type Intent string

const (
	BusinessQuestion   Intent = "business_question"
	Appointment        Intent = "appointment"
	HumanSupport       Intent = "human_support"
	Greeting           Intent = "greeting"
	UnsupportedRequest Intent = "unsupported_request"
)

var intents = []Intent{BusinessQuestion, Appointment, HumanSupport, Greeting, UnsupportedRequest}
